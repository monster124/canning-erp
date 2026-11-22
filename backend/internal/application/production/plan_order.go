package production

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	domainProd "canning-erp/internal/domain/production"
	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

type PlanOrderUseCase struct {
	repo    domainProd.Repository
	bomSvc  BOMService
	fefo    domainInv.FEFOAllocator
	logger  *slog.Logger
	timeout time.Duration
}

func NewPlanOrderUseCase(
	repo domainProd.Repository,
	bomSvc BOMService,
	fefo domainInv.FEFOAllocator,
	logger *slog.Logger,
) *PlanOrderUseCase {
	return &PlanOrderUseCase{
		repo:    repo,
		bomSvc:  bomSvc,
		fefo:    fefo,
		logger:  logger,
		timeout: 60 * time.Second,
	}
}

// PlanOrder — переход draft → planned
//
// Действия:
//   1. Проверка перехода (state machine)
//   2. Получение утверждённой версии BOM для продукта
//   3. Фиксация снимка BOM (bom_snapshot)
//   4. Проверка достаточности сырья (FEFO preview, без списания)
//   5. Резервирование сырья (qty_reserved в stock_lots)
//   6. Создание партии запуска (production_batches)
//   7. Смена статуса → planned
func (uc *PlanOrderUseCase) PlanOrder(
	ctx context.Context,
	db *sql.DB,
	orderID uuid.UUID,
	plannedBy string,
) error {

	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	// 1. Получение заказа
	order, err := uc.repo.GetOrderByID(ctx, db, orderID)
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}

	// 2. Проверка перехода
	if err := domainProd.ValidateTransition(order.Status, domainProd.StatusPlanned); err != nil {
		return err
	}

	// 3. Получение утверждённой BOM
	bomVer, err := uc.bomSvc.GetApprovedVersion(ctx, db, order.ProductID)
	if err != nil {
		return fmt.Errorf("get approved bom: %w", err)
	}

	// 4. Снимок BOM
	snapshot, err := uc.bomSvc.GetSnapshot(ctx, db, bomVer.VersionID)
	if err != nil {
		return fmt.Errorf("get bom snapshot: %w", err)
	}

	// 5. Проверка достаточности сырья (FEFO preview)
	//    Рассчитываем потребность: qty * bom_line.qty * scrap_factor
	warehouseID, err := uc.getRawMaterialsWarehouse(ctx, db)
	if err != nil {
		return fmt.Errorf("get raw materials warehouse: %w", err)
	}

	for _, line := range bomVer.Lines {
		requiredQty := line.Quantity * order.PlannedQty * line.ScrapFactor

		// Preview — без блокировок, только проверка
		preview, err := uc.fefo.Preview(ctx, db, domainInv.FEFORequest{
			ProductID:   line.ProductID,
			WarehouseID: warehouseID,
			Quantity:    requiredQty,
			UOMID:       line.UOMID,
		})
		if err != nil {
			return fmt.Errorf(
				"%w: product %s, required %.3f, available %.3f",
				domainProd.ErrInsufficientMaterials, line.ProductID, requiredQty, preview.TotalAvailable,
			)
		}
	}

	// 6. Резервирование сырья и сохранение
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Сохраняем BOM version + snapshot
	order.BOMVersionID = &bomVer.VersionID
	order.BOMSnapshot = snapshot
	order.Status = domainProd.StatusPlanned
	order.UpdatedBy = plannedBy

	if err := uc.repo.UpdateOrder(ctx, tx, order); err != nil {
		return fmt.Errorf("update order: %w", err)
	}

	// Резервирование: обновляем qty_reserved в stock_lots
	for _, line := range bomVer.Lines {
		requiredQty := line.Quantity * order.PlannedQty * line.ScrapFactor

		// FEFO-аллокация с блокировкой (внутри транзакции)
		result, err := uc.fefo.Allocate(ctx, tx, domainInv.FEFORequest{
			ProductID:   line.ProductID,
			WarehouseID: warehouseID,
			Quantity:    requiredQty,
			UOMID:       line.UOMID,
			AllowNearExpiry: true, // Для производства разрешаем near-expiry
		})
		if err != nil {
			return fmt.Errorf("reserve materials: %w", err)
		}

		// Увеличиваем qty_reserved для каждой аллоцированной партии
		for _, alloc := range result.Allocations {
			_, err := tx.ExecContext(ctx, `
				UPDATE stock_lots
				SET qty_reserved = qty_reserved + $2,
				    updated_at = now(), updated_by = $3
				WHERE id = $1 AND qty_available >= qty_reserved + $2
			`, alloc.LotID, alloc.Quantity, plannedBy)
			if err != nil {
				return fmt.Errorf("reserve lot %s: %w", alloc.LotID, err)
			}

			// НОВОЕ: маппинг заказ → резерв (для корректного CancelOrder)
			_, err = tx.ExecContext(ctx, `
				INSERT INTO production_order_reservations
					(id, order_id, lot_id, product_id, quantity, created_by)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, uuid.New(), order.ID, alloc.LotID, line.ProductID, alloc.Quantity, plannedBy)
			if err != nil {
				return fmt.Errorf("record reservation: %w", err)
			}
		}
	}

	// 7. Создание партии запуска
	batch := &domainProd.ProductionBatch{
		ID:         uuid.New(),
		OrderID:    order.ID,
		BatchNumber: fmt.Sprintf("PB-%s", order.OrderNumber),
		PlannedQty: order.PlannedQty,
		UOMID:      order.UOMID,
		Status:     domainProd.BatchPlanned,
		ProductionDate: &order.OrderDate,
		CreatedBy:  plannedBy,
		UpdatedBy:  plannedBy,
	}

	if err := uc.repo.CreateBatch(ctx, tx, batch); err != nil {
		return fmt.Errorf("create batch: %w", err)
	}

	// 8. Запись события
	if err := uc.repo.RecordEvent(ctx, tx, order.ID,
		domainProd.StatusDraft, domainProd.StatusPlanned,
		"plan", plannedBy, map[string]any{
			"bom_version_id": bomVer.VersionID,
			"batch_id":       batch.ID,
		}); err != nil {
		return fmt.Errorf("record event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit plan: %w", err)
	}

	uc.logger.Info("order planned",
		"order_id", order.ID,
		"bom_version", bomVer.VersionID,
		"batch_id", batch.ID,
		"planned_by", plannedBy,
	)

	return nil
}

func (uc *PlanOrderUseCase) getRawMaterialsWarehouse(ctx context.Context, db *sql.DB) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRowContext(ctx,
		`SELECT id FROM warehouses WHERE warehouse_type = 'raw_materials' AND is_active = true LIMIT 1`,
	).Scan(&id)
	return id, err
}