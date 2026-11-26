package inventory

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
)

// Repository — порт репозитория складского модуля
type Repository interface {
	// --- Приёмка ---
	CreateReceiptDoc(ctx context.Context, db *sql.DB, doc *ReceiptDocument, lines []ReceiptLine) error
	ConfirmReceipt(ctx context.Context, db *sql.DB, docID uuid.UUID, confirmedBy string) error

	// --- Партии ---
	GetLotByID(ctx context.Context, db *sql.DB, id uuid.UUID) (*StockLot, error)
	GetLotsForFEFO(ctx context.Context, db *sql.DB, productID, warehouseID uuid.UUID) ([]*StockLot, error)
	CreateLot(ctx context.Context, db *sql.DB, lot *StockLot) error
	UpdateLotQty(ctx context.Context, db *sql.DB, lotID uuid.UUID, delta float64, updatedBy string) error

	// --- Движения ---
	InsertMovement(ctx context.Context, db *sql.DB, m *StockMovement) error

	// --- Остатки ---
	GetBalance(ctx context.Context, db *sql.DB, productID, warehouseID, locationID uuid.UUID) (*StockBalance, error)
	ListBalances(ctx context.Context, db *sql.DB, filter BalanceFilter) ([]*StockBalance, error)

	// --- Списание ---
	CreateIssueDoc(ctx context.Context, db *sql.DB, doc *IssueDocument, lines []IssueLine) error
	ConfirmIssue(ctx context.Context, db *sql.DB, docID uuid.UUID, allocations []FEFOAllocation, confirmedBy string) error

	// --- Перемещение ---
	CreateTransferDoc(ctx context.Context, db *sql.DB, doc *TransferDocument, lines []TransferLine) error
	ConfirmTransfer(ctx context.Context, db *sql.DB, docID uuid.UUID, confirmedBy string) error

	// --- Инвентаризация ---
	CreateCountSheet(ctx context.Context, db *sql.DB, sheet *CountSheet, lines []CountLine) error
	UpdateCountLine(ctx context.Context, db *sql.DB, lineID uuid.UUID, qtyCounted float64, countedBy string) error
	ConfirmCountSheet(ctx context.Context, db *sql.DB, sheetID uuid.UUID, confirmedBy string) error
}
