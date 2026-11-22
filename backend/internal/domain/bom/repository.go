package bom

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

// DBTX — абстракция над *sql.DB и *sql.Tx (оба удовлетворяют интерфейсу).
// Позволяет методам репозитория работать внутри транзакций use-case'ов.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Repository interface {
	// --- Headers ---
	CreateHeader(ctx context.Context, db DBTX, h *Header) error
	GetHeaderByID(ctx context.Context, db DBTX, id uuid.UUID) (*Header, error)
	GetHeaderByProductID(ctx context.Context, db DBTX, productID uuid.UUID) (*Header, error)

	// --- Versions ---
	CreateVersion(ctx context.Context, db DBTX, v *Version) error
	GetVersionByID(ctx context.Context, db DBTX, id uuid.UUID) (*Version, error)
	GetVersionByIDForUpdate(ctx context.Context, tx DBTX, id uuid.UUID) (*Version, error)
	ListVersionsByHeader(ctx context.Context, db DBTX, headerID uuid.UUID) ([]*Version, error)
	// Для production (PlanOrder) и MRP: действующая версия продукта
	GetApprovedVersionByProduct(ctx context.Context, db DBTX, productID uuid.UUID) (*Version, error)
	ApproveVersionTx(ctx context.Context, tx DBTX, versionID uuid.UUID, approvedBy string) error
	ArchiveVersionTx(ctx context.Context, tx DBTX, versionID uuid.UUID, archivedBy string) error
	// SCD Type 2: архивирует текущую approved-версию header'а (valid_to = now)
	ArchiveCurrentApprovedTx(ctx context.Context, tx DBTX, headerID uuid.UUID, archivedBy string) (int64, error)
	NextVersionNo(ctx context.Context, db DBTX, headerID uuid.UUID) (int, error)

	// --- Lines ---
	AddLine(ctx context.Context, db DBTX, line *Line) error
	UpdateLine(ctx context.Context, db DBTX, line *Line) error
	RemoveLine(ctx context.Context, db DBTX, lineID uuid.UUID) error
	GetLineByID(ctx context.Context, db DBTX, lineID uuid.UUID) (*Line, error)
	GetLinesByVersion(ctx context.Context, db DBTX, versionID uuid.UUID) ([]*Line, error)
	GetLinesWithProductInfo(ctx context.Context, db DBTX, versionID uuid.UUID) ([]LineWithProduct, error)
	CopyLines(ctx context.Context, tx DBTX, fromVersionID, toVersionID uuid.UUID, createdBy string) (int, error)

	// --- Валидация ---
	GetProductInfo(ctx context.Context, db DBTX, productID uuid.UUID) (*ProductInfo, error)
	UOMExists(ctx context.Context, db DBTX, uomID uuid.UUID) (bool, error)
	// Создал бы цикл: productID достижим из componentID через approved-BOM?
	WouldCreateCycle(ctx context.Context, db DBTX, productID, componentID uuid.UUID) (bool, error)
	// Создал бы цикл: headerProductID достижим из компонентов версии?
	WouldVersionCreateCycle(ctx context.Context, db DBTX, versionID, headerProductID uuid.UUID) (bool, error)
}

// VersionWithLineCount — для списка версий
type VersionWithLineCount struct {
	Version
	LineCount int `json:"line_count"`
}

var _ = time.Now // import guard