package report

import (
	"encoding/json"
	"fmt"

	domainReport "canning-erp/internal/domain/report"
)

func getExportHeaders(direction domainReport.TraceDirection, locale string) []ExcelHeader {
	labels := getHeaderLabels()
	getLabel := func(key string) string {
		if t, ok := labels[key]; ok {
			if l, ok := t[locale]; ok {
				return l
			}
			return t["ru"]
		}
		return key
	}

	if direction == domainReport.TraceForward {
		return []ExcelHeader{
			{Field: "depth", Label: getLabel("depth"), Width: 8, Format: "number"},
			{Field: "lot_number", Label: getLabel("lot_number"), Width: 18},
			{Field: "sku", Label: getLabel("sku"), Width: 15},
			{Field: "product_name", Label: getLabel("product_name"), Width: 30},
			{Field: "product_type", Label: getLabel("product_type"), Width: 15},
			{Field: "order_number", Label: getLabel("order_number"), Width: 18},
			{Field: "shipped_to_customer", Label: getLabel("customer"), Width: 25},
			{Field: "issue_doc_number", Label: getLabel("issue_doc"), Width: 18},
			{Field: "shipped_qty", Label: getLabel("qty"), Width: 12, Format: "number"},
			{Field: "shipped_date", Label: getLabel("date"), Width: 12, Format: "date"},
		}
	}

	return []ExcelHeader{
		{Field: "depth", Label: getLabel("depth"), Width: 8, Format: "number"},
		{Field: "lot_number", Label: getLabel("lot_number"), Width: 18},
		{Field: "sku", Label: getLabel("sku"), Width: 15},
		{Field: "product_name", Label: getLabel("product_name"), Width: 30},
		{Field: "product_type", Label: getLabel("product_type"), Width: 15},
		{Field: "order_number", Label: getLabel("order_number"), Width: 18},
		{Field: "supplier_name", Label: getLabel("supplier"), Width: 25},
		{Field: "supplier_lot", Label: getLabel("supplier_lot"), Width: 18},
		{Field: "quality_certificate", Label: getLabel("quality_cert"), Width: 18},
		{Field: "received_at", Label: getLabel("received"), Width: 14, Format: "date"},
	}
}

func (s *TraceabilityService) ExportTrace(tree any, format string) ([]byte, string, error) {
	switch format {
	case "json", "":
		b, err := json.Marshal(tree)
		return b, "application/json", err
	default:
		return nil, "", fmt.Errorf("unsupported export format: %s", format)
	}
}
