package export

import (
	"context"
	"fmt"
	"time"

	"canning-erp/internal/application/report"
	"github.com/xuri/excelize/v2"
)

type ExcelExporterImpl struct{}

func NewExcelExporter() *ExcelExporterImpl {
	return &ExcelExporterImpl{}
}

func (e *ExcelExporterImpl) Export(
	ctx context.Context,
	data []map[string]any,
	headers []report.ExcelHeader,
	locale string,
	title string,
) ([]byte, error) {

	f := excelize.NewFile()
	defer f.Close()

	sheetName := "Report"
	f.SetSheetName(f.GetSheetName(0), sheetName)

	// ── Стили ──
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"4472C4"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border: []excelize.Border{
			{Type: "left", Color: "CCCCCC", Style: 1},
			{Type: "right", Color: "CCCCCC", Style: 1},
			{Type: "top", Color: "CCCCCC", Style: 1},
			{Type: "bottom", Color: "CCCCCC", Style: 1},
		},
	})

	dateStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt: 14, // dd-mm-yyyy
	})

	numberStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt: 4, // #,##0.000
	})

	currencyStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt: 8, // #,##0.00 ₽ (или по локали)
	})

	_ = f.MergeCell(sheetName, "A1", "D1")
	_ = f.SetColWidth(sheetName, "A", "D", 18)
	// ── Заголовок отчёта ──
	f.MergeCell(sheetName, "A1", fmt.Sprintf("%s1", colName(len(headers))))
	f.SetCellValue(sheetName, "A1", title)
	f.SetCellStyle(sheetName, "A1", fmt.Sprintf("%s1", colName(len(headers))), titleStyle)
	f.SetRowHeight(sheetName, 1, 30)

	// Подзаголовок: дата генерации
	f.SetCellValue(sheetName, "A2", fmt.Sprintf("Generated: %s", time.Now().Format("2006-01-02 15:04:05")))

	// ── Заголовки колонок (строка 4) ──
	headerRow := 4
	for i, h := range headers {
		col := colName(i + 1)
		cell := fmt.Sprintf("%s%d", col, headerRow)
		f.SetCellValue(sheetName, cell, h.Label)
		f.SetCellStyle(sheetName, cell, cell, headerStyle)
		f.SetColWidth(sheetName, col, h.Width)
	}
	f.SetRowHeight(sheetName, headerRow, 25)

	// ── Данные ──
	for rowIdx, row := range data {
		excelRow := headerRow + 1 + rowIdx
		for colIdx, h := range headers {
			cell := fmt.Sprintf("%s%d", colName(colIdx+1), excelRow)
			val := row[h.Field]

			// Форматирование по типу
			switch h.Format {
			case "date":
				if s, ok := val.(string); ok {
					t, err := time.Parse("2006-01-02", s[:10])
					if err == nil {
						f.SetCellValue(sheetName, cell, t)
						f.SetCellStyle(sheetName, cell, cell, dateStyle)
						continue
					}
				}
				f.SetCellValue(sheetName, cell, val)

			case "number":
				f.SetCellValue(sheetName, cell, val)
				f.SetCellStyle(sheetName, cell, cell, numberStyle)

			case "currency":
				f.SetCellValue(sheetName, cell, val)
				f.SetCellStyle(sheetName, cell, cell, currencyStyle)

			default:
				f.SetCellValue(sheetName, cell, val)
			}
		}
	}

	// ── Freeze panes (закрепляем заголовки) ──
	f.SetPanes(sheetName, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      headerRow,
		TopLeftCell: fmt.Sprintf("A%d", headerRow+1),
	})

	// ── Auto-filter ──
	if len(data) > 0 {
		lastCol := colName(len(headers))
		lastRow := headerRow + len(data)
		f.AutoFilter(sheetName, fmt.Sprintf("A%d:%s%d", headerRow, lastCol, lastRow), nil)
	}

	// ── Запись в buffer ──
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write excel buffer: %w", err)
	}

	return buf.Bytes(), nil
}

// colName — преобразует номер колонки в буквенное обозначение (1 → A, 27 → AA)
func colName(n int) string {
	if n <= 0 {
		return "A"
	}
	name := ""
	for n > 0 {
		name = string(rune('A'+(n-1)%26)) + name
		n = (n - 1) / 26
	}
	return name
}
