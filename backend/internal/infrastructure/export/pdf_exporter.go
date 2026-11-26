package export

import (
	"context"
	"fmt"
	"time"

	"canning-erp/internal/application/report"
	"github.com/signintech/gopdf"
)

type PDFExporterImpl struct{}

func NewPDFExporter() *PDFExporterImpl {
	return &PDFExporterImpl{}
}

func (p *PDFExporterImpl) Export(
	ctx context.Context,
	data []map[string]any,
	columns []report.PDFColumn,
	locale string,
	title string,
	subtitle string,
) ([]byte, error) {

	pdf := gopdf.GoPdf{}
	pdf.Start(gopdf.Config{
		PageSize: gopdf.Rect{W: 842, H: 595}, // A4 landscape (points)
	})

	// Шрифт (TTF загружается из embedded FS)
	err := pdf.AddTTFFont("dejavu", "assets/fonts/DejaVuSans.ttf")
	if err != nil {
		return nil, fmt.Errorf("add font: %w", err)
	}

	pdf.SetFont("dejavu", "", 10)

	// ── Заголовок ──
	pdf.SetFontSize(16)
	pdf.SetX(40)
	pdf.SetY(30)
	pdf.Cell(nil, title)

	pdf.SetFontSize(10)
	pdf.SetX(40)
	pdf.SetY(50)
	pdf.Cell(nil, subtitle)

	pdf.SetX(600)
	pdf.SetY(30)
	pdf.Cell(nil, fmt.Sprintf("Generated: %s", time.Now().Format("2006-01-02 15:04")))

	// ── Таблица ──
	marginLeft := 40.0
	marginTop := 70.0
	rowHeight := 18.0
	headerHeight := 22.0

	// Расчёт ширин колонок (пропорционально)
	totalWidth := 762.0 // 842 - 2*40
	colWidths := make([]float64, len(columns))
	totalProportion := 0.0
	for _, c := range columns {
		totalProportion += c.Width
	}
	for i, c := range columns {
		colWidths[i] = (c.Width / totalProportion) * totalWidth
	}

	// Заголовки таблицы
	pdf.SetFillColor(68, 114, 196) // #4472C4
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFontSize(9)

	x := marginLeft
	y := marginTop
	for i, col := range columns {
		pdf.RectFromUpperLeftWithStyle(x, y, 842, 595, "D")
		pdf.SetX(x + 3)
		pdf.SetY(y + 3)
		pdf.Cell(nil, truncateText(col.Label, colWidths[i]-6))
		x += colWidths[i]
	}

	// Данные
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFontSize(8)

	y += headerHeight

	for rowIdx, row := range data {
		// Проверка: нужна ли новая страница
		if y > 540 {
			pdf.AddPage()
			y = marginTop
		}

		// Зебра-строки
		if rowIdx%2 == 0 {
			pdf.SetFillColor(240, 240, 245)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}

		x = marginLeft
		for i, col := range columns {
			pdf.RectFromUpperLeftWithStyle(x, y, 842, 595, "D")

			val := formatValue(row[col.Field], locale)
			text := truncateText(val, colWidths[i]-6)

			pdf.SetX(x + 3)
			pdf.SetY(y + 3)
			pdf.Cell(nil, text)

			x += colWidths[i]
		}

		y += rowHeight
	}

	// Подвал: количество строк
	pdf.SetFontSize(8)
	pdf.SetX(40)
	pdf.SetY(565)
	pdf.Cell(nil, fmt.Sprintf("Total rows: %d", len(data)))

	// ── Запись в buffer ──
	buf := pdf.GetBytesPdf()
	return buf, nil
}

func formatValue(val any, locale string) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		// Обрезаем timestamps до даты
		if len(v) >= 10 && v[4] == '-' {
			return v[:10]
		}
		return v
	case time.Time:
		return v.Format("2006-01-02")
	case float64:
		return fmt.Sprintf("%.3f", v)
	case int:
		return fmt.Sprintf("%d", v)
	case int64:
		return fmt.Sprintf("%d", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func truncateText(text string, maxWidth float64) string {
	// Приблизительная оценка: 1 символ ≈ 4.5pt при fontsize=8
	maxChars := int(maxWidth / 4.5)
	if len(text) <= maxChars {
		return text
	}
	if maxChars < 4 {
		return text[:maxChars]
	}
	return text[:maxChars-3] + "..."
}
