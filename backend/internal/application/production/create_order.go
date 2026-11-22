package production

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	domainProd "canning-erp/internal/domain/production"
	"github.com/google/uuid"
)

type CreateOrderUseCase struct {
	repo   domainProd.Repository
	bomSvc BOMService          // Получение актуальной BOM (из Промта 4)
	logger *slog.Logger
}

// BOMService — порт для взаимодействия с модулем BOM
type BOMService interface {
	GetApprovedVersion(ctx context.Context, db *sql.DB, productID uuid.UUID) (*BOMVersionDTO, error)
	GetSnapshot(ctx context.Context, db *sql.DB, versionID uuid.UUID) (map[string]any, error)
}

type BOMVersionDTO struct {
	VersionID uuid.UUID
	VersionNo int
	Lines     []BOMLineDTO
}

type BOMLineDTO struct {
	ProductID    uuid.UUID
	Quantity     float64
	UOMID        uuid.UUID
	ScrapFactor  float64 // Коэффициент потерь (напр. 1.05 = +5%)
}

// CreateOrder — создание производственного заказа в статусе draft
func (uc *CreateOrderUseCase) CreateOrder(
	ctx context.Context,
	db *sql.DB,
	input domainProd.CreateOrderInput,
	createdBy string,
) (*domainProd.ProductionOrder, error) {

	// 1. Валидация
	if input.PlannedQty <= 0 {
		return nil, fmt.Errorf("planned_qty must be positive")
	}
	if input.ProductID == uuid.Nil {
		return nil, fmt.Errorf("product_id is required")
	}

	// 2. Генерация номера заказа
	orderNumber := generateOrderNumber()

	// 3. Создание сущности
	order := &domainProd.ProductionOrder{
		ID:              uuid.New(),
		OrderNumber:     orderNumber,
		OrderDate:       time.Now(),
		ProductID:       input.ProductID,
		PlannedQty:      input.PlannedQty,
		UOMID:           input.UOMID,
		Status:          domainProd.StatusDraft,
		Priority:        input.Priority,
		PlannedStartDate: input.PlannedStartDate,
		PlannedEndDate:   input.PlannedEndDate,
		CustomerID:       input.CustomerID,
		CustomerOrderRef: input.CustomerOrderRef,
		Notes:           input.Notes,
		CreatedBy:       createdBy,
		UpdatedBy:       createdBy,
	}

	// 4. Генерация операций из шаблонов (по типу продукта)
	operations, err := uc.generateOperations(ctx, db, order.ID, input.ProductID, createdBy)
	if err != nil {
		return nil, fmt.Errorf("generate operations: %w", err)
	}

	// 5. Сохранение
	if err := uc.repo.CreateOrder(ctx, db, order, operations); err != nil {
		return nil, fmt.Errorf("create order: %w", err)
	}

	uc.logger.Info("production order created",
		"order_id", order.ID,
		"order_number", order.OrderNumber,
		"product_id", input.ProductID,
		"planned_qty", input.PlannedQty,
		"operations", len(operations),
	)

	return order, nil
}

// generateOperations — генерирует этапы из шаблонов
func (uc *CreateOrderUseCase) generateOperations(
	ctx context.Context,
	db *sql.DB,
	orderID uuid.UUID,
	productID uuid.UUID,
	createdBy string,
) ([]domainProd.ProductionOperation, error) {

	// Читаем тип продукта
	var prodType string
	err := db.QueryRowContext(ctx,
		`SELECT product_type FROM products WHERE id = $1`, productID,
	).Scan(&prodType)
	if err != nil {
		return nil, fmt.Errorf("get product type: %w", err)
	}

	// Читаем шаблоны операций для данного типа продукта
	rows, err := db.QueryContext(ctx, `
		SELECT operation_type, sequence_no, name, description, planned_duration_min, default_parameters
		FROM operation_templates
		WHERE product_type = $1
		ORDER BY sequence_no
	`, prodType)
	if err != nil {
		return nil, fmt.Errorf("query operation templates: %w", err)
	}
	defer rows.Close()

	var ops []domainProd.ProductionOperation
	for rows.Next() {
		var op domainProd.ProductionOperation
		var duration sql.NullInt64
		var paramsJSON []byte

		if err := rows.Scan(&op.OperationType, &op.SequenceNo, &op.Name, &op.Description,
			&duration, &paramsJSON); err != nil {
			return nil, fmt.Errorf("scan template: %w", err)
		}

		op.ID = uuid.New()
		op.OrderID = orderID
		op.Status = domainProd.OpPending
		op.Parameters = unmarshalParams(paramsJSON)
		if duration.Valid {
			d := int(duration.Int64)
			op.PlannedDurationMin = &d
		}
		op.CreatedBy = createdBy
		op.UpdatedBy = createdBy

		ops = append(ops, op)
	}

	return ops, rows.Err()
}

func generateOrderNumber() string {
	return fmt.Sprintf("PO-%s-%d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
}

func unmarshalParams(b []byte) map[string]any {
	if len(b) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}