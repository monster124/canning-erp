package report

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ReportType — тип отчёта
type ReportType string

const (
	ReportStockBalances   ReportType = "stock_balances"
	ReportStockMovements  ReportType = "stock_movements"
	ReportFEFOExpiry      ReportType = "fefo_expiry_triage"
	ReportProduction      ReportType = "production_summary"
	ReportMRPDeficit      ReportType = "mrp_deficit"
)

// ExportFormat — формат экспорта
type ExportFormat string

const (
	ExportExcel ExportFormat = "excel"
	ExportPDF   ExportFormat = "pdf"
	ExportJSON  ExportFormat = "json"
)

// ReportRequest — запрос на отчёт
type ReportRequest struct {
	Type       ReportType              `json:"type"`
	Format     ExportFormat            `json:"format"`
	Parameters map[string]any          `json:"parameters"`
	Locale     string                  `json:"locale"`     // Для локализации заголовков
}

// ReportResult — результат отчёта
type ReportResult struct {
	Type        ReportType
	Format      ExportFormat
	FileName    string
	Data        []byte                // Бинарные данные (Excel/PDF)
	Rows        []map[string]any      // Для JSON-формата
	GeneratedAt time.Time
	DurationMs  int64
}

// ReportDefinition — определение отчёта из БД
type ReportDefinition struct {
	ID            uuid.UUID
	Code          string
	Name          string
	Description   string
	Category      string
	QueryTemplate string
	Parameters    []ReportParameter
	SupportsExcel bool
	SupportsPDF   bool
}

type ReportParameter struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

var (
	ErrReportNotFound      = errors.New("report definition not found")
	ErrInvalidParameter    = errors.New("invalid report parameter")
	ErrUnsupportedFormat   = errors.New("unsupported export format")
)

// Repository — порт репозитория отчётов
type Repository interface {
	GetDefinition(ctx context.Context, db *sql.DB, code string) (*ReportDefinition, error)
	ExecuteQuery(ctx context.Context, db *sql.DB, query string, args []any) ([]map[string]any, error)
}