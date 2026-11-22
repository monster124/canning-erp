// internal/application/report/headers.go
package report

import (
	domainReport "canning-erp/internal/domain/report"
)

// getExcelHeaders — возвращает локализованные заголовки для Excel
func getExcelHeaders(reportType domainReport.ReportType, locale string) []ExcelHeader {
	// Базовый словарь заголовков: key → {locale → label}
	labels := getHeaderLabels()

	getLabel := func(key string) string {
		if translations, ok := labels[key]; ok {
			if label, ok := translations[locale]; ok {
				return label
			}
			return translations["ru"] // fallback
		}
		return key
	}

	switch reportType {
	case domainReport.ReportStockBalances:
		return []ExcelHeader{
			{Field: "sku", Label: getLabel("sku"), Width: 15},
			{Field: "product_name", Label: getLabel("product_name"), Width: 35},
			{Field: "product_type", Label: getLabel("product_type"), Width: 18},
			{Field: "warehouse_code", Label: getLabel("warehouse"), Width: 12},
			{Field: "warehouse_name", Label: getLabel("warehouse_name"), Width: 20},
			{Field: "location_code", Label: getLabel("location"), Width: 12},
			{Field: "uom_symbol", Label: getLabel("uom"), Width: 8},
			{Field: "qty_on_hand", Label: getLabel("qty_on_hand"), Width: 14, Format: "number"},
			{Field: "qty_reserved", Label: getLabel("qty_reserved"), Width: 14, Format: "number"},
			{Field: "qty_available", Label: getLabel("qty_available"), Width: 14, Format: "number"},
		}

	case domainReport.ReportFEFOExpiry:
		return []ExcelHeader{
			{Field: "lot_number", Label: getLabel("lot_number"), Width: 18},
			{Field: "sku", Label: getLabel("sku"), Width: 15},
			{Field: "product_name", Label: getLabel("product_name"), Width: 35},
			{Field: "warehouse_code", Label: getLabel("warehouse"), Width: 12},
			{Field: "qty_available", Label: getLabel("qty_available"), Width: 14, Format: "number"},
			{Field: "uom_symbol", Label: getLabel("uom"), Width: 8},
			{Field: "production_date", Label: getLabel("production_date"), Width: 14, Format: "date"},
			{Field: "expiry_date", Label: getLabel("expiry_date"), Width: 14, Format: "date"},
			{Field: "days_until_expiry", Label: getLabel("days_until_expiry"), Width: 12, Format: "number"},
			{Field: "triage_level", Label: getLabel("triage_level"), Width: 14},
			{Field: "stock_value", Label: getLabel("stock_value"), Width: 14, Format: "currency"},
		}

	case domainReport.ReportProduction:
		return []ExcelHeader{
			{Field: "order_number", Label: getLabel("order_number"), Width: 18},
			{Field: "order_date", Label: getLabel("date"), Width: 12, Format: "date"},
			{Field: "sku", Label: getLabel("sku"), Width: 15},
			{Field: "product_name", Label: getLabel("product_name"), Width: 35},
			{Field: "planned_qty", Label: getLabel("planned_qty"), Width: 14, Format: "number"},
			{Field: "actual_qty", Label: getLabel("actual_qty"), Width: 14, Format: "number"},
			{Field: "scrap_qty", Label: getLabel("scrap_qty"), Width: 12, Format: "number"},
			{Field: "yield_pct", Label: getLabel("yield"), Width: 10, Format: "number"},
			{Field: "status", Label: getLabel("status"), Width: 14},
			{Field: "duration_days", Label: getLabel("duration_days"), Width: 12, Format: "number"},
		}

	case domainReport.ReportMRPDeficit:
		return []ExcelHeader{
			{Field: "sku", Label: getLabel("sku"), Width: 15},
			{Field: "product_name", Label: getLabel("product_name"), Width: 35},
			{Field: "total_gross_qty", Label: getLabel("gross_qty"), Width: 14, Format: "number"},
			{Field: "total_on_hand", Label: getLabel("on_hand"), Width: 12, Format: "number"},
			{Field: "total_incoming", Label: getLabel("incoming"), Width: 12, Format: "number"},
			{Field: "total_net_qty", Label: getLabel("net_qty"), Width: 14, Format: "number"},
			{Field: "earliest_need_date", Label: getLabel("need_date"), Width: 12, Format: "date"},
			{Field: "supplier_name", Label: getLabel("supplier"), Width: 25},
			{Field: "rounded_order_qty", Label: getLabel("order_qty"), Width: 14, Format: "number"},
			{Field: "unit_price", Label: getLabel("unit_price"), Width: 12, Format: "currency"},
			{Field: "total_cost", Label: getLabel("total_cost"), Width: 14, Format: "currency"},
			{Field: "latest_order_date", Label: getLabel("latest_order_date"), Width: 14, Format: "date"},
		}

	default:
		return nil
	}
}

func getPDFColumns(reportType domainReport.ReportType, locale string) []PDFColumn {
	headers := getExcelHeaders(reportType, locale)
	columns := make([]PDFColumn, len(headers))
	for i, h := range headers {
		columns[i] = PDFColumn{Field: h.Field, Label: h.Label, Width: h.Width}
	}
	return columns
}

// getHeaderLabels — словарь локализованных заголовков
func getHeaderLabels() map[string]map[string]string {
	return map[string]map[string]string{
		"sku":              {"ru": "Артикул", "en": "SKU", "bg": "Артикул"},
		"product_name":     {"ru": "Наименование", "en": "Product Name", "bg": "Наименование"},
		"product_type":     {"ru": "Тип", "en": "Type", "bg": "Тип"},
		"warehouse":        {"ru": "Склад", "en": "Warehouse", "bg": "Склад"},
		"warehouse_name":   {"ru": "Наименование склада", "en": "Warehouse Name", "bg": "Име на склад"},
		"location":         {"ru": "Локация", "en": "Location", "bg": "Локация"},
		"uom":              {"ru": "Ед.", "en": "UoM", "bg": "Мер.ед."},
		"qty_on_hand":      {"ru": "На складе", "en": "On Hand", "bg": "Наличност"},
		"qty_reserved":     {"ru": "Резерв", "en": "Reserved", "bg": "Резервирано"},
		"qty_available":    {"ru": "Доступно", "en": "Available", "bg": "Налично"},
		"lot_number":       {"ru": "Партия", "en": "Lot", "bg": "Партида"},
		"production_date":  {"ru": "Дата произв.", "en": "Prod. Date", "bg": "Дата произв."},
		"expiry_date":      {"ru": "Срок годности", "en": "Expiry Date", "bg": "Срок годност"},
		"days_until_expiry":{"ru": "Дней до истеч.", "en": "Days Until Expiry", "bg": "Дни до изтичане"},
		"triage_level":     {"ru": "Срочность", "en": "Triage", "bg": "Спешност"},
		"stock_value":      {"ru": "Стоимость", "en": "Value", "bg": "Стойност"},
		"order_number":     {"ru": "№ заказа", "en": "Order №", "bg": "№ поръчка"},
		"date":             {"ru": "Дата", "en": "Date", "bg": "Дата"},
		"planned_qty":      {"ru": "План", "en": "Planned", "bg": "Планирано"},
		"actual_qty":       {"ru": "Факт", "en": "Actual", "bg": "Фактически"},
		"scrap_qty":        {"ru": "Брак", "en": "Scrap", "bg": "Брак"},
		"yield":            {"ru": "Выход %", "en": "Yield %", "bg": "Добив %"},
		"status":           {"ru": "Статус", "en": "Status", "bg": "Статус"},
		"duration_days":    {"ru": "Длительность (дн)", "en": "Duration (days)", "bg": "Продължителност (дни)"},
		"gross_qty":        {"ru": "Валовая потр.", "en": "Gross Req.", "bg": "Брутна потреб."},
		"on_hand":          {"ru": "Остаток", "en": "On Hand", "bg": "Наличност"},
		"incoming":         {"ru": "Ожидается", "en": "Incoming", "bg": "Очаквани"},
		"net_qty":          {"ru": "Чистая потр.", "en": "Net Req.", "bg": "Нетна потреб."},
		"need_date":        {"ru": "Дата потр.", "en": "Need Date", "bg": "Дата потреб."},
		"supplier":         {"ru": "Поставщик", "en": "Supplier", "bg": "Доставчик"},
		"order_qty":        {"ru": "Заказать", "en": "Order Qty", "bg": "Поръчка"},
		"unit_price":       {"ru": "Цена", "en": "Unit Price", "bg": "Цена"},
		"total_cost":       {"ru": "Сумма", "en": "Total Cost", "bg": "Общо"},
		"latest_order_date":{"ru": "Крайняя дата заказа", "en": "Latest Order Date", "bg": "Крайна дата поръчка"},
	}
}