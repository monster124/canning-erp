package report

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainReport "canning-erp/internal/domain/report"
)

type ReportService struct {
	repo     domainReport.Repository
	excel    ExcelExporter
	pdf      PDFExporter
	logger   *slog.Logger
	timeout  time.Duration
}

// ExcelExporter — порт для генерации Excel
type ExcelExporter interface {
	Export(ctx context.Context, data []map[string]any, headers []ExcelHeader, locale string, title string) ([]byte, error)
}

type ExcelHeader struct {
	Field      string
	Label      string
	Width      float64
	Format     string // "date", "number", "currency", "text"
}

// PDFExporter — порт для генерации PDF
type PDFExporter interface {
	Export(ctx context.Context, data []map[string]any, headers []PDFColumn, locale string, title string, subtitle string) ([]byte, error)
}

type PDFColumn struct {
	Field string
	Label string
	Width float64
}

func NewReportService(
	repo domainReport.Repository,
	excel ExcelExporter,
	pdf PDFExporter,
	logger *slog.Logger,
) *ReportService {
	return &ReportService{
		repo:    repo,
		excel:   excel,
		pdf:     pdf,
		logger:  logger,
		timeout: 60 * time.Second,
	}
}

// Generate — генерация отчёта
func (s *ReportService) Generate(
	ctx context.Context,
	db *sql.DB,
	req domainReport.ReportRequest,
) (*domainReport.ReportResult, error) {

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	startTime := time.Now()

	// 1. Получение определения отчёта
	def, err := s.repo.GetDefinition(ctx, db, string(req.Type))
	if err != nil {
		return nil, fmt.Errorf("get report definition: %w", err)
	}

	// 2. Валидация параметров
	if err := validateParameters(def.Parameters, req.Parameters); err != nil {
		return nil, fmt.Errorf("validate parameters: %w", err)
	}

	// 3. Подготовка аргументов для SQL-запроса
	args, err := prepareQueryArgs(def.Parameters, req.Parameters)
	if err != nil {
		return nil, fmt.Errorf("prepare query args: %w", err)
	}

	// 4. Выполнение запроса
	rows, err := s.repo.ExecuteQuery(ctx, db, def.QueryTemplate, args)
	if err != nil {
		return nil, fmt.Errorf("execute report query: %w", err)
	}

	// 5. Формирование результата
	result := &domainReport.ReportResult{
		Type:        req.Type,
		GeneratedAt: time.Now(),
		Rows:        rows,
	}

	locale := req.Locale
	if locale == "" {
		locale = "ru"
	}

	fileName := fmt.Sprintf("%s_%s", req.Type, time.Now().Format("20060102_150405"))

	switch req.Format {
	case domainReport.ExportJSON:
		result.Format = domainReport.ExportJSON
		result.FileName = fileName + ".json"

	case domainReport.ExportExcel:
		if !def.SupportsExcel {
			return nil, domainReport.ErrUnsupportedFormat
		}
		headers := getExcelHeaders(req.Type, locale)
		data, err := s.excel.Export(ctx, rows, headers, locale, def.Name)
		if err != nil {
			return nil, fmt.Errorf("export excel: %w", err)
		}
		result.Format = domainReport.ExportExcel
		result.FileName = fileName + ".xlsx"
		result.Data = data

	case domainReport.ExportPDF:
		if !def.SupportsPDF {
			return nil, domainReport.ErrUnsupportedFormat
		}
		columns := getPDFColumns(req.Type, locale)
		subtitle := fmt.Sprintf("Период: %s — %s",
			getParamString(req.Parameters, "date_from"),
			getParamString(req.Parameters, "date_to"),
		)
		data, err := s.pdf.Export(ctx, rows, columns, locale, def.Name, subtitle)
		if err != nil {
			return nil, fmt.Errorf("export pdf: %w", err)
		}
		result.Format = domainReport.ExportPDF
		result.FileName = fileName + ".pdf"
		result.Data = data

	default:
		return nil, domainReport.ErrUnsupportedFormat
	}

	result.DurationMs = time.Since(startTime).Milliseconds()

	s.logger.Info("report generated",
		"type", req.Type,
		"format", req.Format,
		"rows", len(rows),
		"duration_ms", result.DurationMs,
	)

	return result, nil
}

// validateParameters — проверка обязательных параметров
func validateParameters(params []domainReport.ReportParameter, provided map[string]any) error {
	for _, p := range params {
		if p.Required {
			val, ok := provided[p.Name]
			if !ok || val == nil || val == "" {
				return fmt.Errorf("%w: parameter '%s' is required", domainReport.ErrInvalidParameter, p.Name)
			}
		}
	}
	return nil
}

// prepareQueryArgs — преобразование параметров в аргументы SQL ($1, $2...)
func prepareQueryArgs(params []domainReport.ReportParameter, provided map[string]any) ([]any, error) {
	var args []any
	for _, p := range params {
		val := provided[p.Name]
		if val == nil || val == "" {
			args = append(args, nil)
		} else {
			args = append(args, val)
		}
	}
	return args, nil
}

func getParamString(params map[string]any, key string) string {
	if v, ok := params[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return "—"
}