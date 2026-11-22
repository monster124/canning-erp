package handler

import (
	"net/http"
	"time"

	"canning-erp/internal/application/report"
	domainReport "canning-erp/internal/domain/report"
	"canning-erp/internal/interfaces/http/middleware"
)

type ReportHandler struct {
	reportUC *report.ReportService
}

// GenerateReport — POST /api/reports/generate
// Body: { type, format, parameters, locale }
func (h *ReportHandler) GenerateReport(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var req domainReport.ReportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Locale из контекста запроса (middleware устанавливает из JWT/tenant)
	if req.Locale == "" {
		req.Locale = "ru"
	}

	result, err := h.reportUC.Generate(r.Context(), db, req)
	if err != nil {
		switch {
		case errors.Is(err, domainReport.ErrReportNotFound):
			writeJSONError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domainReport.ErrInvalidParameter):
			writeJSONError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domainReport.ErrUnsupportedFormat):
			writeJSONError(w, http.StatusBadRequest, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	// Для JSON — отдаём как JSON
	if result.Format == domainReport.ExportJSON {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":         result.Type,
			"rows":         result.Rows,
			"generated_at": result.GeneratedAt,
			"duration_ms":  result.DurationMs,
		})
		return
	}

	// Для бинарных форматов — отдаём файл
	contentType := "application/octet-stream"
	switch result.Format {
	case domainReport.ExportExcel:
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case domainReport.ExportPDF:
		contentType = "application/pdf"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, result.FileName))
	w.Header().Set("Content-Length", strconv.Itoa(len(result.Data)))
	w.Header().Set("X-Report-Duration-Ms", strconv.FormatInt(result.DurationMs, 10))

	_, _ = w.Write(result.Data)
}

// GetDashboardData — GET /api/dashboard
// Агрегированные данные для дашборда
func (h *ReportHandler) GetDashboardData(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	dashboard, err := h.buildDashboard(r.Context(), db)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(dashboard)
}

// DashboardData — структура ответа дашборда
type DashboardData struct {
	ExpiryTriage   ExpiryTriageSummary   `json:"expiry_triage"`
	Production     ProductionSummary     `json:"production"`
	MRPDeficit     MRPDeficitSummary     `json:"mrp_deficit"`
	StockValue     StockValueSummary     `json:"stock_value"`
	RecentAlerts   []RecentAlert         `json:"recent_alerts"`
}

type ExpiryTriageSummary struct {
	Expired   int     `json:"expired"`
	Critical  int     `json:"critical"`   // ≤ 3 дня
	Urgent    int     `json:"urgent"`     // ≤ 7 дней
	Warning   int     `json:"warning"`    // ≤ 30 дней
	TotalValue float64 `json:"total_value_at_risk"`
}

type ProductionSummary struct {
	InProgress  int     `json:"in_progress"`
	Planned     int     `json:"planned"`
	CompletedToday int  `json:"completed_today"`
	AvgYieldPct float64 `json:"avg_yield_pct"`
	TotalScrap  float64 `json:"total_scrap_today"`
}

type MRPDeficitSummary struct {
	TotalDeficitItems int     `json:"total_deficit_items"`
	TotalOrderValue   float64 `json:"total_order_value"`
	UrgentOrders      int     `json:"urgent_orders"` // latest_order_date ≤ today+3
}

type StockValueSummary struct {
	TotalValue     float64 `json:"total_stock_value"`
	RawMaterials   float64 `json:"raw_materials_value"`
	FinishedGoods  float64 `json:"finished_goods_value"`
	Packaging      float64 `json:"packaging_value"`
}

type RecentAlert struct {
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	Severity  string    `json:"severity"`
	Timestamp time.Time `json:"timestamp"`
}

func (h *ReportHandler) buildDashboard(ctx context.Context, db *sql.DB) (*DashboardData, error) {
	dashboard := &DashboardData{}

	// 1. FEFO-триаж
	rows, err := db.QueryContext(ctx, `
		SELECT triage_level, count(*), COALESCE(SUM(stock_value), 0)
		FROM v_fefo_expiry_triage
		GROUP BY triage_level
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var level string
			var count int
			var value float64
			_ = rows.Scan(&level, &count, &value)
			switch level {
			case "expired":
				dashboard.ExpiryTriage.Expired = count
				dashboard.ExpiryTriage.TotalValue += value
			case "critical":
				dashboard.ExpiryTriage.Critical = count
				dashboard.ExpiryTriage.TotalValue += value
			case "urgent":
				dashboard.ExpiryTriage.Urgent = count
			case "warning":
				dashboard.ExpiryTriage.Warning = count
			}
		}
	}

	// 2. Производство
	err = db.QueryRowContext(ctx, `
		SELECT
			count(*) FILTER (WHERE status = 'in_progress'),
			count(*) FILTER (WHERE status = 'planned'),
			count(*) FILTER (WHERE status = 'completed' AND actual_end_date = CURRENT_DATE),
			COALESCE(AVG(actual_qty / NULLIF(planned_qty, 0)) FILTER (WHERE status = 'completed' AND actual_end_date = CURRENT_DATE) * 100, 0),
			COALESCE(SUM(scrap_qty) FILTER (WHERE actual_end_date = CURRENT_DATE), 0)
		FROM production_orders
	`).Scan(
		&dashboard.Production.InProgress,
		&dashboard.Production.Planned,
		&dashboard.Production.CompletedToday,
		&dashboard.Production.AvgYieldPct,
		&dashboard.Production.TotalScrap,
	)

	// 3. MRP дефицит
	err = db.QueryRowContext(ctx, `
		SELECT
			count(*),
			COALESCE(SUM(total_cost), 0),
			count(*) FILTER (WHERE latest_order_date <= CURRENT_DATE + INTERVAL '3 days')
		FROM v_mrp_deficit
	`).Scan(
		&dashboard.MRPDeficit.TotalDeficitItems,
		&dashboard.MRPDeficit.TotalOrderValue,
		&dashboard.MRPDeficit.UrgentOrders,
	)

	// 4. Стоимость запасов
	err = db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(b.qty_on_hand * COALESCE(sm.unit_cost, 0)), 0),
			COALESCE(SUM(b.qty_on_hand * COALESCE(sm.unit_cost, 0)) FILTER (WHERE p.product_type = 'raw_material'), 0),
			COALESCE(SUM(b.qty_on_hand * COALESCE(sm.unit_cost, 0)) FILTER (WHERE p.product_type = 'finished_good'), 0),
			COALESCE(SUM(b.qty_on_hand * COALESCE(sm.unit_cost, 0)) FILTER (WHERE p.product_type = 'packaging'), 0)
		FROM stock_balances b
		JOIN products p ON p.id = b.product_id
		LEFT JOIN LATERAL (
			SELECT sm.unit_cost
			FROM stock_movements sm
			WHERE sm.lot_id IN (SELECT id FROM stock_lots WHERE product_id = b.product_id AND warehouse_id = b.warehouse_id)
			  AND sm.unit_cost IS NOT NULL
			ORDER BY sm.created_at DESC LIMIT 1
		) sm ON true
	`).Scan(
		&dashboard.StockValue.TotalValue,
		&dashboard.StockValue.RawMaterials,
		&dashboard.StockValue.FinishedGoods,
		&dashboard.StockValue.Packaging,
	)

	return dashboard, nil
}