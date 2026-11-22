package production

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ================================================================
// Value Objects — статусы и типы
// ================================================================

type OrderStatus string

const (
	StatusDraft        OrderStatus = "draft"
	StatusPlanned      OrderStatus = "planned"
	StatusInProgress   OrderStatus = "in_progress"
	StatusQualityCheck OrderStatus = "quality_check"
	StatusCompleted    OrderStatus = "completed"
	StatusRejected     OrderStatus = "rejected"
	StatusCancelled    OrderStatus = "cancelled"
)

type OperationStatus string

const (
	OpPending   OperationStatus = "pending"
	OpRunning   OperationStatus = "running"
	OpCompleted OperationStatus = "completed"
	OpSkipped   OperationStatus = "skipped"
	OpFailed    OperationStatus = "failed"
)

type OperationType string

const (
	OpPreparation    OperationType = "preparation"
	OpBlanching      OperationType = "blanching"
	OpFilling        OperationType = "filling"
	OpSealing        OperationType = "sealing"
	OpSterilization  OperationType = "sterilization"
	OpCooling        OperationType = "cooling"
	OpLabeling       OperationType = "labeling"
	OpPackaging      OperationType = "packaging"
	OpQualityControl OperationType = "quality_control"
)

type BatchStatus string

const (
	BatchPlanned    BatchStatus = "planned"
	BatchInProgress BatchStatus = "in_progress"
	BatchCompleted  BatchStatus = "completed"
	BatchRejected   BatchStatus = "rejected"
	BatchOnHold     BatchStatus = "on_hold"
)

type QCResult string

const (
	QCPass        QCResult = "pass"
	QPConditional QCResult = "conditional"
	QCFail        QCResult = "fail"
)

// ================================================================
// Entities
// ================================================================

type ProductionOrder struct {
	ID               uuid.UUID
	OrderNumber      string
	OrderDate        time.Time
	PlannedStartDate *time.Time
	PlannedEndDate   *time.Time
	ActualStartDate  *time.Time
	ActualEndDate    *time.Time

	ProductID    uuid.UUID
	PlannedQty   float64
	ActualQty    float64
	ScrapQty     float64
	UOMID        uuid.UUID

	BOMVersionID  *uuid.UUID
	BOMSnapshot   map[string]any

	Status     OrderStatus
	Priority   int

	CustomerID        *uuid.UUID
	CustomerOrderRef  string

	MaterialsConsumed bool
	ConsumptionDocID  *uuid.UUID
	ReceiptDocID      *uuid.UUID

	Notes string

	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
}

type ProductionBatch struct {
	ID                uuid.UUID
	OrderID           uuid.UUID
	BatchNumber       string
	PlannedQty        float64
	ActualQty         float64
	ScrapQty          float64
	UOMID             uuid.UUID
	Status            BatchStatus
	ProductionDate    *time.Time
	ExpiryDate        *time.Time
	TargetWarehouseID *uuid.UUID
	TargetLocationID  *uuid.UUID
	Notes             string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	CreatedBy         string
	UpdatedBy         string
}

type ProductionOperation struct {
	ID                uuid.UUID
	OrderID           uuid.UUID
	BatchID           *uuid.UUID
	SequenceNo        int
	OperationType     OperationType
	Name              string
	Description       string
	PlannedDurationMin *int
	ActualStartAt     *time.Time
	ActualEndAt       *time.Time
	Parameters        map[string]any
	MaterialsConsumed bool
	ConsumptionDocID  *uuid.UUID
	InputQty          *float64
	OutputQty         *float64
	ScrapQty          float64
	YieldPct          *float64
	Status            OperationStatus
	SkipReason        string
	OperatorID        *uuid.UUID
	OperatorName      string
	Notes             string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	CreatedBy         string
	UpdatedBy         string
}

type QualityCheck struct {
	ID            uuid.UUID
	OrderID       uuid.UUID
	BatchID       *uuid.UUID
	OperationID   *uuid.UUID
	CheckType     string
	Name          string
	Result        QCResult
	MeasuredValue *float64
	Unit          string
	SpecMin       *float64
	SpecMax       *float64
	SpecTarget    *float64
	IsWithinSpec  *bool
	CheckedBy     string
	CheckedAt     time.Time
	Notes         string
	AttachmentPath string
	CreatedAt     time.Time
	CreatedBy     string
}

type MaterialConsumption struct {
	ID             uuid.UUID
	OrderID        uuid.UUID
	OperationID    *uuid.UUID
	BatchID        *uuid.UUID
	ProductID      uuid.UUID
	LotID          uuid.UUID
	Quantity       float64
	UOMID          uuid.UUID
	IssueDocID     *uuid.UUID
	MovementID     *int64
	ConsumptionType string
	Reason         string
	CreatedAt      time.Time
	CreatedBy      string
}

// ================================================================
// DTOs
// ================================================================

type CreateOrderInput struct {
	ProductID        uuid.UUID `json:"product_id"`
	PlannedQty       float64   `json:"planned_qty"`
	UOMID            uuid.UUID `json:"uom_id"`
	PlannedStartDate *time.Time `json:"planned_start_date"`
	PlannedEndDate   *time.Time `json:"planned_end_date"`
	Priority         int       `json:"priority"`
	CustomerID       *uuid.UUID `json:"customer_id"`
	CustomerOrderRef string    `json:"customer_order_ref"`
	Notes            string    `json:"notes"`
}

type StartOperationInput struct {
	OperationID uuid.UUID `json:"operation_id"`
	OperatorID  uuid.UUID `json:"operator_id"`
	InputQty    *float64  `json:"input_qty"`
}

type CompleteOperationInput struct {
	OperationID  uuid.UUID  `json:"operation_id"`
	OutputQty    *float64   `json:"output_qty"`
	ScrapQty     float64    `json:"scrap_qty"`
	Notes        string     `json:"notes"`
}

type QCInput struct {
	OrderID       uuid.UUID  `json:"order_id"`
	BatchID       *uuid.UUID `json:"batch_id"`
	OperationID   *uuid.UUID `json:"operation_id"`
	CheckType     string     `json:"check_type"`
	Name          string     `json:"name"`
	Result        QCResult   `json:"result"`
	MeasuredValue *float64   `json:"measured_value"`
	Unit          string     `json:"unit"`
	SpecMin       *float64   `json:"spec_min"`
	SpecMax       *float64   `json:"spec_max"`
	SpecTarget    *float64   `json:"spec_target"`
	Notes         string     `json:"notes"`
}

// ================================================================
// Errors
// ================================================================

var (
	ErrOrderNotFound          = errors.New("production order not found")
	ErrInvalidTransition      = errors.New("invalid status transition")
	ErrBOMNotApproved         = errors.New("bom version is not approved")
	ErrBOMNotFound            = errors.New("bom version not found for product")
	ErrOperationNotFound      = errors.New("operation not found")
	ErrOperationNotRunning    = errors.New("operation is not running")
	ErrOperationAlreadyDone   = errors.New("operation already completed")
	ErrMaterialsAlreadyConsumed = errors.New("materials already consumed for this order")
	ErrInsufficientMaterials  = errors.New("insufficient raw materials in stock")
	ErrNotAllOperationsDone   = errors.New("not all operations are completed")
	ErrQCFailBlocked          = errors.New("quality check failed, order cannot be completed")
	ErrBatchNotFound          = errors.New("production batch not found")
	ErrConcurrentConsumption  = errors.New("concurrent material consumption detected for this order")
	ErrReservationInsufficient = errors.New("stock lot reservation is insufficient for release")
)
