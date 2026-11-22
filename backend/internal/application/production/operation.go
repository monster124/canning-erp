package production

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainProd "canning-erp/internal/domain/production"
	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

type OperationUseCase struct {
	repo    domainProd.Repository
	bomSvc  BOMService
	fefo    domainInv.FEFOAllocator
	logger  *slog.Logger
	timeout time.Duration
}

func NewOperationUseCase(
	repo domainProd.Repository,
	bomSvc BOMService,
	fefo domainInv.FEFOAllocator,
	logger *slog.Logger,
) *OperationUseCase {
	return &OperationUseCase{
		repo:    repo,
		bomSvc:  bomSvc,
		fefo:    fefo,
		logger:  logger,
		timeout: 30 * time.Second,
	}
}

// ================================================================
// StartOperation — запуск этапа (pending → running)
// ================================================================

func (uc *OperationUseCase) StartOperation(
	ctx context.Context,
	db *sql.DB,
	input domainProd.StartOperationInput,
	startedBy string,
) error {

	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем операцию
	op, err := uc.lockOperation(ctx, tx, input.OperationID)
	if err != nil {
		return err
	}

	// 2. Проверка статуса
	if op.Status != domainProd.OpPending {
		return fmt.Errorf("%w: operation %s status=%s",
			domainProd.ErrOperationAlreadyDone, op.ID, op.Status)
	}

	// 3. Проверка, что заказ в статусе in_progress
	order, err := uc.repo.GetOrderByID(ctx, db, op.OrderID)
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}
	if order.Status != domainProd.StatusInProgress {
		return fmt.Errorf("order must be in_progress to start operations")
	}

	// 4. Проверка последовательности: предыдущая операция должна быть завершена
	if op.SequenceNo > 1 {
		var prevStatus string
		err = tx.QueryRowContext(ctx, `
			SELECT status::text FROM production_operations
			WHERE order_id = $1 AND sequence_no = $2
		`, op.OrderID, op.SequenceNo-1).Scan(&prevStatus)
		if err != nil {
			return fmt.Errorf("check previous operation: %w", err)
		}
		if prevStatus != string(domainProd.OpCompleted) && prevStatus != string(domainProd.OpSkipped) {
			return fmt.Errorf("previous operation (seq %d) must be completed first", op.SequenceNo-1)
		}
	}

	// 5. Обновление
	now := time.Now()
	op.Status = domainProd.OpRunning
	op.ActualStartAt = &now
	op.OperatorID = &input.OperatorID
	if input.InputQty != nil {
		op.InputQty = input.InputQty
	}
	op.UpdatedBy = startedBy

	if err := uc.repo.UpdateOperation(ctx, tx, op); err != nil {
		return fmt.Errorf("update operation: %w", err)
	}

	return tx.Commit()
}

// ================================================================
// CompleteOperation — завершение этапа + списание сырья
// ================================================================

func (uc *OperationUseCase) CompleteOperation(
	ctx context.Context,
	db *sql.DB,
	input domainProd.CompleteOperationInput,
	completedBy string,
) error {

	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем операцию
	op, err := uc.lockOperation(ctx, tx, input.OperationID)
	if err != nil {
		return err
	}

	// 2. Проверка статуса
	if op.Status != domainProd.OpRunning {
		return fmt.Errorf("%w: operation %s status=%s",
			domainProd.ErrOperationNotRunning, op.ID, op.Status)
	}

	// 3. ⚠️ Проверка: не было ли уже списания по этой операции
	if op.MaterialsConsumed {
		return fmt.Errorf("%w: operation %s",
			domainProd.ErrMaterialsAlreadyConsumed, op.ID)
	}

	// 4. Списание сырья по FEFO (если для этой операции есть компоненты в BOM)
	order, err := uc.repo.GetOrderByID(ctx, db, op.OrderID)
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}

	// Получаем компоненты для данной операции из BOM snapshot
	components := uc.getComponentsForOperation(order.BOMSnapshot, op.OperationType, order.PlannedQty)

	if len(components) > 0 {
		warehouseID, err := uc.getRawMaterialsWarehouse(ctx, tx)
		if err != nil {
			return fmt.Errorf("get warehouse: %w", err)
		}

		// Создаём issue document для списания
		issueDocID := uuid.New()
		issueDocNumber := fmt.Sprintf("ISS-PROD-%s-OP%d", order.OrderNumber, op.SequenceNo)

		_, err = tx.ExecContext(ctx, `
			INSERT INTO issue_documents
				(id, doc_number, doc_date, warehouse_id, status, issue_reason,
				 production_order_id, notes, created_by, updated_by)
			VALUES ($1, $2, CURRENT_DATE, $3, 'draft', 'production', $4, $5, $6, $6)
		`, issueDocID, issueDocNumber, warehouseID, order.ID,
			fmt.Sprintf("Auto: operation %s completion", op.Name), completedBy)
		if err != nil {
			return fmt.Errorf("create issue doc: %w", err)
		}

		// FEFO-аллокация и списание для каждого компонента
		var allAllocations []domainInv.FEFOAllocation

		for _, comp := range components {
			result, err := uc.fefo.Allocate(ctx, tx, domainInv.FEFORequest{
				ProductID:       comp.ProductID,
				WarehouseID:     warehouseID,
				Quantity:        comp.Quantity,
				UOMID:           comp.UOMID,
				AllowNearExpiry: true,
				NearExpiryDays:  7,
			})
			if err != nil {
				return fmt.Errorf("allocate material %s for operation %s: %w",
					comp.ProductID, op.Name, err)
			}

			allAllocations = append(allAllocations, result.Allocations...)

			// Записываем строки issue document
			for _, alloc := range result.Allocations {
				_, err = tx.ExecContext(ctx, `
					INSERT INTO issue_lines
						(id, issue_id, line_no, product_id, lot_id, quantity, uom_id,
						 created_by, updated_by)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
				`, uuid.New(), issueDocID, len(allAllocations),
					alloc.ProductID, alloc.LotID, alloc.Quantity, alloc.UOMID, completedBy)
				if err != nil {
					return fmt.Errorf("insert issue line: %w", err)
				}
			}
		}

		// Записываем движения (триггеры обновят lot + balance)
		for _, alloc := range allAllocations {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO stock_movements
					(movement_type, product_id, lot_id,
					 from_warehouse_id, from_location_id,
					 quantity, uom_id, doc_type, doc_id, doc_number, reason, created_by)
				VALUES ('issue', $1, $2, $3,
				        (SELECT location_id FROM stock_lots WHERE id = $2),
				        $4, $5, 'issue', $6, $7, $8, $9)
			`, alloc.ProductID, alloc.LotID, warehouseID,
				alloc.Quantity, alloc.UOMID, issueDocID, issueDocNumber,
				fmt.Sprintf("production: %s / op: %s", order.OrderNumber, op.Name),
				completedBy)
			if err != nil {
				return fmt.Errorf("insert movement: %w", err)
			}

			// Снимаем резерв
			_, err = tx.ExecContext(ctx, `
				UPDATE stock_lots
				SET qty_reserved = GREATEST(qty_reserved - $2, 0),
				    updated_at = now(), updated_by = $3
				WHERE id = $1
			`, alloc.LotID, alloc.Quantity, completedBy)
			if err != nil {
				return fmt.Errorf("release reservation: %w", err)
			}

			// Записываем consumption
			consumption := &domainProd.MaterialConsumption{
				ID:              uuid.New(),
				OrderID:         order.ID,
				OperationID:     &op.ID,
				ProductID:       alloc.ProductID,
				LotID:           alloc.LotID,
				Quantity:        alloc.Quantity,
				UOMID:           alloc.UOMID,
				IssueDocID:      &issueDocID,
				ConsumptionType: "standard",
				Reason:          fmt.Sprintf("operation: %s", op.Name),
				CreatedBy:       completedBy,
			}
			if err := uc.repo.RecordConsumption(ctx, tx, consumption); err != nil {
				return fmt.Errorf("record consumption: %w", err)
			}
		}

		// Подтверждаем issue document
		_, err = tx.ExecContext(ctx, `
			UPDATE issue_documents SET status = 'confirmed', updated_at = now(), updated_by = $2
			WHERE id = $1
		`, issueDocID, completedBy)
		if err != nil {
			return fmt.Errorf("confirm issue doc: %w", err)
		}

		op.ConsumptionDocID = &issueDocID
		op.MaterialsConsumed = true
	}

	// 5. Обновление операции
	now := time.Now()
	op.Status = domainProd.OpCompleted
	op.ActualEndAt = &now
	if input.OutputQty != nil {
		op.OutputQty = input.OutputQty
	}
	op.ScrapQty = input.ScrapQty
	op.Notes = input.Notes
	op.UpdatedBy = completedBy

	if err := uc.repo.UpdateOperation(ctx, tx, op); err != nil {
		return fmt.Errorf("update operation: %w", err)
	}

	// 6. Проверка: все ли операции завершены?
	allOps, err := uc.repo.GetOperationsByOrder(ctx, db, op.OrderID)
	if err != nil {
		return fmt.Errorf("get operations: %w", err)
	}

	allDone := true
	for _, o := range allOps {
		if o.Status != domainProd.OpCompleted && o.Status != domainProd.OpSkipped {
			allDone = false
			break
		}
	}

	// Если все завершены → переводим заказ в quality_check
	if allDone {
		if err := domainProd.ValidateTransition(order.Status, domainProd.StatusQualityCheck); err == nil {
			if err := uc.repo.UpdateOrderStatus(ctx, tx, order.ID,
				domainProd.StatusQualityCheck, completedBy); err != nil {
				return fmt.Errorf("update order status: %w", err)
			}

			_ = uc.repo.RecordEvent(ctx, tx, order.ID,
				order.Status, domainProd.StatusQualityCheck,
				"all_operations_completed", completedBy, nil)
		}
	}

	return tx.Commit()
}

// ================================================================
// Вспомогательные методы
// ================================================================

// lockOperation — блокирует операцию FOR UPDATE (предотвращает параллельное списание)
func (uc *OperationUseCase) lockOperation(
	ctx context.Context,
	tx *sql.Tx,
	operationID uuid.UUID,
) (*domainProd.ProductionOperation, error) {

	row := tx.QueryRowContext(ctx, `
		SELECT id, order_id, batch_id, sequence_no, operation_type, name, description,
		       planned_duration_min, actual_start_at, actual_end_at,
		       parameters, materials_consumed, consumption_doc_id,
		       input_qty, output_qty, scrap_qty, status, skip_reason,
		       operator_id, operator_name, notes,
		       created_at, updated_at, created_by, updated_by
		FROM production_operations
		WHERE id = $1
		FOR UPDATE
	`, operationID)

	var op domainProd.ProductionOperation
	var batchID sql.NullString
	var duration sql.NullInt64
	var startAt, endAt sql.NullTime
	var paramsJSON []byte
	var consDocID sql.NullString
	var inputQty, outputQty sql.NullFloat64
	var operatorID sql.NullString

	err := row.Scan(
		&op.ID, &op.OrderID, &batchID, &op.SequenceNo, &op.OperationType, &op.Name, &op.Description,
		&duration, &startAt, &endAt,
		&paramsJSON, &op.MaterialsConsumed, &consDocID,
		&inputQty, &outputQty, &op.ScrapQty, &op.Status, &op.SkipReason,
		&operatorID, &op.OperatorName, &op.Notes,
		&op.CreatedAt, &op.UpdatedAt, &op.CreatedBy, &op.UpdatedBy,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domainProd.ErrOperationNotFound
		}
		return nil, fmt.Errorf("lock operation: %w", err)
	}

	// Маппинг nullable
	if batchID.Valid {
		id, _ := uuid.Parse(batchID.String)
		op.BatchID = &id
	}
	if duration.Valid {
		d := int(duration.Int64)
		op.PlannedDurationMin = &d
	}
	if startAt.Valid {
		op.ActualStartAt = &startAt.Time
	}
	if endAt.Valid {
		op.ActualEndAt = &endAt.Time
	}
	if consDocID.Valid {
		id, _ := uuid.Parse(consDocID.String)
		op.ConsumptionDocID = &id
	}
	if inputQty.Valid {
		op.InputQty = &inputQty.Float64
	}
	if outputQty.Valid {
		op.OutputQty = &outputQty.Float64
	}
	if operatorID.Valid {
		id, _ := uuid.Parse(operatorID.String)
		op.OperatorID = &id
	}
	op.Parameters = unmarshalParams(paramsJSON)

	return &op, nil
}

// BOMComponent — компонент для списания
type BOMComponent struct {
	ProductID uuid.UUID
	Quantity  float64
	UOMID     uuid.UUID
}

// getComponentsForOperation — извлекает компоненты BOM для конкретной операции
// из снимка BOM. Компоненты могут быть привязаны к операциям в BOM (поле operation_type).
func (uc *OperationUseCase) getComponentsForOperation(
	bomSnapshot map[string]any,
	opType domainProd.OperationType,
	plannedQty float64,
) []BOMComponent {

	var components []BOMComponent

	// Парсим snapshot (структура зависит от реализации BOM в Промте 4)
	linesRaw, ok := bomSnapshot["lines"]
	if !ok {
		return components
	}

	lines, ok := linesRaw.([]any)
	if !ok {
		return components
	}

	for _, lineRaw := range lines {
		line, ok := lineRaw.(map[string]any)
		if !ok {
			continue
		}

		// Фильтр по operation_type (если указан в BOM line)
		lineOpType, _ := line["operation_type"].(string)
		if lineOpType != "" && lineOpType != string(opType) {
			continue
		}

		productIDStr, _ := line["product_id"].(string)
		productID, err := uuid.Parse(productIDStr)
		if err != nil {
			continue
		}

		qty, _ := line["quantity"].(float64)
		uomIDStr, _ := line["uom_id"].(string)
		uomID, err := uuid.Parse(uomIDStr)
		if err != nil {
			continue
		}

		scrapFactor, _ := line["scrap_factor"].(float64)
		if scrapFactor == 0 {
			scrapFactor = 1.0
		}

		components = append(components, BOMComponent{
			ProductID: productID,
			Quantity:  qty * plannedQty * scrapFactor,
			UOMID:     uomID,
		})
	}

	return components
}

func (uc *OperationUseCase) getRawMaterialsWarehouse(ctx context.Context, tx *sql.Tx) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM warehouses WHERE warehouse_type = 'raw_materials' AND is_active = true LIMIT 1`,
	).Scan(&id)
	return id, err
}