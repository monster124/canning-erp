package production

import (
	"context"
	"time"
	"database/sql"

	"github.com/google/uuid"
)

type ReservedMaterial struct {
	LotID    uuid.UUID
	ProductID uuid.UUID
	Quantity float64
}

type Repository interface {
	// --- Orders ---
	CreateOrder(ctx context.Context, db dbtx.DBTX, order *ProductionOrder, operations []ProductionOperation) error
	GetOrderByID(ctx context.Context, db dbtx.DBTX, id uuid.UUID) (*ProductionOrder, error)
	UpdateOrderStatus(ctx context.Context, tx dbtx.DBTX, id uuid.UUID, status OrderStatus, updatedBy string) error
	UpdateOrder(ctx context.Context, db dbtx.DBTX, order *ProductionOrder) error
	ListOrders(ctx context.Context, db dbtx.DBTX, filter OrderFilter) ([]*ProductionOrder, int, error)

	// --- Operations ---
	GetOperationsByOrder(ctx context.Context, db dbtx.DBTX, orderID uuid.UUID) ([]*ProductionOperation, error)
	GetOperationByID(ctx context.Context, db dbtx.DBTX, id uuid.UUID) (*ProductionOperation, error)
	UpdateOperation(ctx context.Context, tx dbtx.DBTX, op *ProductionOperation) error

	// --- Batches ---
	CreateBatch(ctx context.Context, db dbtx.DBTX, batch *ProductionBatch) error
	GetBatchByID(ctx context.Context, db dbtx.DBTX, id uuid.UUID) (*ProductionBatch, error)
	UpdateBatch(ctx context.Context, tx dbtx.DBTX, batch *ProductionBatch) error

	// --- Material consumption ---
	RecordConsumption(ctx context.Context, tx dbtx.DBTX, c *MaterialConsumption) error
	GetConsumptionsByOrder(ctx context.Context, db dbtx.DBTX, orderID uuid.UUID) ([]*MaterialConsumption, error)

	// --- Quality checks ---
	CreateQC(ctx context.Context, db dbtx.DBTX, qc *QualityCheck) error
	GetQCsByOrder(ctx context.Context, db dbtx.DBTX, orderID uuid.UUID) ([]*QualityCheck, error)

	// --- Events ---
	RecordEvent(ctx context.Context, tx dbtx.DBTX, orderID uuid.UUID, from, to OrderStatus, eventType, performedBy string, details map[string]any) error
	GetEvents(ctx context.Context, db dbtx.DBTX, orderID uuid.UUID) ([]map[string]any, error)
	
	// GetOrderForUpdate — блокировка заказа внутри транзакции
	GetOrderForUpdate(ctx context.Context, tx dbtx.DBTX, id uuid.UUID) (*ProductionOrder, error)

	// UpdateOrderStatusTx — смена статуса внутри транзакции
	UpdateOrderStatusTx(ctx context.Context, tx dbtx.DBTX, id uuid.UUID, status OrderStatus, updatedBy string) error
	
	// GetReservationsForOrder — резервы, привязанные к заказу.
	// План резервирования записывал qty_reserved в stock_lots,
	// но НЕ сохранял маппинг заказ→партия. Добавляем таблицу (миграция 0008).
	GetReservationsForOrder(ctx context.Context, tx dbtx.DBTX, orderID uuid.UUID) ([]ReservedMaterial, error)

	// ReleaseReservation — уменьшение qty_reserved c проверкой неотрицательности
	ReleaseReservation(ctx context.Context, tx dbtx.DBTX, lotID uuid.UUID, qty float64, updatedBy string) error
}

type OrderFilter struct {
	Status     *OrderStatus
	ProductID  *uuid.UUID
	DateFrom   *time.Time
	DateTo     *time.Time
	Limit      int
	Offset     int
}
