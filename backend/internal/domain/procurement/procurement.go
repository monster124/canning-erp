package procurement

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ================================================================
// Value Objects
// ================================================================

type POStatus string
const (
	PODraft             POStatus = "draft"
	POSent              POStatus = "sent"
	POConfirmed         POStatus = "confirmed"
	POPartiallyReceived POStatus = "partially_received"
	POReceived          POStatus = "received"
	POCancelled         POStatus = "cancelled"
)

// State machine:
//   draft → sent → confirmed → partially_received → received
//   Любой не-принятый статус (кроме received) → cancelled
//   CancelPO разрешён ТОЛЬКО без приёмок (бизнес-проверка в use-case)
var validPOTransitions = map[POStatus][]POStatus{
	PODraft:             {POSent, POCancelled},
	POSent:              {POConfirmed, POPartiallyReceived, POReceived, POCancelled},
	POConfirmed:         {POPartiallyReceived, POReceived, POCancelled},
	POPartiallyReceived: {POReceived},
	POReceived:          {},
	POCancelled:         {},
}

type POFilter struct {
	Status     *POStatus
	SupplierID *uuid.UUID
	Limit      int
	Offset     int
}

func ValidatePOTransition(from, to POStatus) error {
	for _, s := range validPOTransitions[from] {
		if s == to {
			return nil
		}
	}
	return ErrInvalidPOTransition
}

// ================================================================
// Entities
// ================================================================

type PurchaseOrder struct {
	ID                  uuid.UUID
	PONumber            string
	SupplierID          uuid.UUID
	Status              POStatus
	ExpectedDate        *time.Time
	MRPRecommendationID *uuid.UUID
	Currency            string
	TotalValue          float64
	Notes               string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	CreatedBy           string
	UpdatedBy           string
}

type PurchaseOrderLine struct {
	ID          uuid.UUID
	POID        uuid.UUID
	LineNo      int
	ProductID   uuid.UUID
	Quantity    float64
	UOMID       uuid.UUID
	QtyReceived float64
	UnitPrice   float64
	Currency    string
	Notes       string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CreatedBy   string
	UpdatedBy   string
}

// LineWithProduct — для UI
type LineWithProduct struct {
	PurchaseOrderLine
	ProductSKU    string
	ProductName   string
	UOMSymbol     string
	SupplierName  string
}

// ================================================================
// DTOs
// ================================================================

type POLineInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  float64   `json:"quantity"`
	UOMID     uuid.UUID `json:"uom_id"`
	UnitPrice float64   `json:"unit_price"`
	Notes     string    `json:"notes"`
}

type CreatePOInput struct {
	SupplierID          uuid.UUID      `json:"supplier_id"`
	ExpectedDate        *time.Time     `json:"expected_date"`
	Notes               string         `json:"notes"`
	Lines               []POLineInput  `json:"lines"`
	MRPRecommendationID *uuid.UUID     `json:"mrp_recommendation_id,omitempty"`
}

type ReceiveLineInput struct {
	POLineID  uuid.UUID `json:"po_line_id"`
	Quantity  float64   `json:"quantity"`
	LocationID *uuid.UUID `json:"location_id,omitempty"` // nil → default продукта
	LotNumber string    `json:"lot_number,omitempty"`   // "" → автогенерация
}

type ReceiveInput struct {
	POID        uuid.UUID          `json:"po_id"`
	WarehouseID uuid.UUID          `json:"warehouse_id"`
	Lines       []ReceiveLineInput `json:"lines"`
}

// ================================================================
// Errors
// ================================================================

var (
	ErrPONotFound          = errors.New("purchase order not found")
	ErrPOLineNotFound      = errors.New("purchase order line not found")
	ErrInvalidPOTransition = errors.New("invalid purchase order status transition")
	ErrPOHasReceipts       = errors.New("purchase order has receipts, cannot cancel")
	ErrNoLines             = errors.New("purchase order must have at least one line")
	ErrReceiveExceeds      = errors.New("receive quantity exceeds remaining on PO line")
	ErrSupplierInactive    = errors.New("supplier is not active")
	ErrProductInactive     = errors.New("product is not active")
	ErrInvalidQty          = errors.New("quantity must be positive")
	ErrInvalidPrice        = errors.New("unit price must be non-negative")
)

// ================================================================
// Repository (DBTX-паттерн — как bom.Repository из Шага 1)
// ================================================================

type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Repository interface {
	CreatePO(ctx context.Context, tx DBTX, po *PurchaseOrder, lines []PurchaseOrderLine) error
	GetPOByID(ctx context.Context, db DBTX, id uuid.UUID) (*PurchaseOrder, error)
	GetPOByIDForUpdate(ctx context.Context, tx DBTX, id uuid.UUID) (*PurchaseOrder, error)
	GetLinesWithProduct(ctx context.Context, db DBTX, poID uuid.UUID) ([]LineWithProduct, error)
	GetLineForUpdate(ctx context.Context, tx DBTX, lineID uuid.UUID) (*PurchaseOrderLine, error)
	UpdateStatus(ctx context.Context, tx DBTX, poID uuid.UUID, status POStatus, updatedBy string) error
	UpdateLineReceived(ctx context.Context, tx DBTX, lineID uuid.UUID, deltaQty float64, updatedBy string) error
	ListPOs(ctx context.Context, db *sql.DB, f POFilter) ([]*PurchaseOrder, int, error)
	HasActiveReceipts(ctx context.Context, tx DBTX, poID uuid.UUID) (bool, error)
}
