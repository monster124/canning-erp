package inventory

import (
	"time"

	"github.com/google/uuid"
)

type DocStatus string

const (
	DocDraft     DocStatus = "draft"
	DocConfirmed DocStatus = "confirmed"
	DocCancelled DocStatus = "cancelled"
)

type ReceiptDocument struct {
	ID                uuid.UUID
	DocNumber         string
	DocDate           time.Time
	SupplierID        uuid.UUID
	WarehouseID       uuid.UUID
	Status            DocStatus
	SupplierDocNumber string
	SupplierDocDate   *time.Time
	Notes             string
	CreatedBy         string
	UpdatedBy         string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type ReceiptLine struct {
	ID             uuid.UUID
	ReceiptID      uuid.UUID
	LineNo         int
	ProductID      uuid.UUID
	Quantity       float64
	UOMID          uuid.UUID
	LotNumber      string
	ProductionDate *time.Time
	ExpiryDate     *time.Time
	LocationID     uuid.UUID
	UnitCost       *float64
	Notes          string
	CreatedBy      string
	UpdatedBy      string
}

type IssueDocument struct {
	ID          uuid.UUID
	DocNumber   string
	DocDate     time.Time
	WarehouseID uuid.UUID
	Status      DocStatus
	Notes       string
	CreatedBy   string
	UpdatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type IssueLine struct {
	ID        uuid.UUID
	IssueID   uuid.UUID
	LineNo    int
	ProductID uuid.UUID
	Quantity  float64
	UOMID     uuid.UUID
	LotID     *uuid.UUID
	CreatedBy string
	UpdatedBy string
}

type TransferDocument struct {
	ID              uuid.UUID
	DocNumber       string
	FromWarehouseID uuid.UUID
	ToWarehouseID   uuid.UUID
	Status          DocStatus
	Notes           string
	CreatedBy       string
	UpdatedBy       string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type TransferLine struct {
	ID             uuid.UUID
	TransferID     uuid.UUID
	LineNo         int
	ProductID      uuid.UUID
	LotID          uuid.UUID
	Quantity       float64
	UOMID          uuid.UUID
	FromLocationID uuid.UUID
	ToLocationID   uuid.UUID
}

type CountSheet struct {
	ID          uuid.UUID
	DocNumber   string
	WarehouseID uuid.UUID
	LocationID  *uuid.UUID
	ProductID   *uuid.UUID
	CountType   string
	Status      DocStatus
	Notes       string
	CreatedBy   string
	UpdatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CountLine struct {
	ID          uuid.UUID
	SheetID     uuid.UUID
	LineNo      int
	ProductID   uuid.UUID
	LocationID  uuid.UUID
	UOMID       uuid.UUID
	SystemQty   float64
	CountedQty  float64
	QtyExpected float64
}

type StockBalance struct {
	ID             uuid.UUID
	ProductID      uuid.UUID
	WarehouseID    uuid.UUID
	LocationID     uuid.UUID
	UOMID          uuid.UUID
	QtyOnHand      float64
	QtyReserved    float64
	QtyAvailable   float64
	LastMovementAt *time.Time
}

type BalanceFilter struct {
	WarehouseID  *uuid.UUID
	LocationID   *uuid.UUID
	ProductID    *uuid.UUID
	OnlyPositive bool
	Limit        int
	Offset       int
}
