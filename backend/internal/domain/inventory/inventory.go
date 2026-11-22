package inventory

import (
	"time"

	"github.com/google/uuid"
)

// --- Value Objects ---

type MovementType string

const (
	MovementReceipt       MovementType = "receipt"
	MovementProductionIn  MovementType = "production_in"
	MovementIssue         MovementType = "issue"
	MovementTransferIn    MovementType = "transfer_in"
	MovementTransferOut   MovementType = "transfer_out"
	MovementAdjustmentIn  MovementType = "adjustment_in"
	MovementAdjustmentOut MovementType = "adjustment_out"
	MovementScrap         MovementType = "scrap"
	MovementReturnIn      MovementType = "return_in"
)

type LotStatus string

const (
	LotActive     LotStatus = "active"
	LotQuarantine LotStatus = "quarantine"
	LotBlocked    LotStatus = "blocked"
	LotExpired    LotStatus = "expired"
	LotDepleted   LotStatus = "depleted"
)

// --- Entities ---

type StockLot struct {
	ID                 uuid.UUID
	LotNumber          string
	ProductID          uuid.UUID
	WarehouseID        uuid.UUID
	LocationID         uuid.UUID
	UOMID              uuid.UUID
	QtyReceived        float64
	QtyAvailable       float64
	QtyReserved        float64
	ProductionDate     *time.Time
	ExpiryDate         *time.Time
	ReceivedAt         time.Time
	SupplierID         *uuid.UUID
	SupplierLot        string
	Status             LotStatus
	QualityCertificate string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CreatedBy          string
	UpdatedBy          string
}

type StockMovement struct {
	ID              int64
	MovementType    MovementType
	ProductID       uuid.UUID
	LotID           *uuid.UUID
	FromWarehouseID *uuid.UUID
	FromLocationID  *uuid.UUID
	ToWarehouseID   *uuid.UUID
	ToLocationID    *uuid.UUID
	Quantity        float64
	UOMID           uuid.UUID
	DocType         string
	DocID           *uuid.UUID
	DocNumber       string
	Reason          string
	UnitCost        *float64
	Notes           string
	CreatedAt       time.Time
	CreatedBy       string
}

// --- DTOs ---

type ReceiptLineInput struct {
	ProductID       uuid.UUID  `json:"product_id"`
	Quantity        float64    `json:"quantity"`
	UOMID           uuid.UUID  `json:"uom_id"`
	LotNumber       string     `json:"lot_number"`
	ProductionDate  *time.Time `json:"production_date"`
	ExpiryDate      *time.Time `json:"expiry_date"`
	LocationID      uuid.UUID  `json:"location_id"`
	UnitCost        *float64   `json:"unit_cost"`
	Notes           string     `json:"notes"`
}

type ReceiptInput struct {
	SupplierID         *uuid.UUID        `json:"supplier_id"`
	WarehouseID        uuid.UUID         `json:"warehouse_id"`
	SupplierDocNumber  string            `json:"supplier_doc_number"`
	SupplierDocDate    *time.Time        `json:"supplier_doc_date"`
	Lines              []ReceiptLineInput `json:"lines"`
	Notes              string            `json:"notes"`
}

type IssueLineInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  float64   `json:"quantity"`
	UOMID     uuid.UUID `json:"uom_id"`
	Notes     string    `json:"notes"`
}

type IssueInput struct {
	WarehouseID uuid.UUID        `json:"warehouse_id"`
	IssueReason string           `json:"issue_reason"` // production, sale, scrap
	Lines       []IssueLineInput `json:"lines"`
	Notes       string           `json:"notes"`
}



