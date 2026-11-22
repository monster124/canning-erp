package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"canning-erp/internal/domain/mrp"
	"github.com/google/uuid"
)

type MRPRepository struct{}

func NewMRPRepository() *MRPRepository { return &MRPRepository{} }

// ================================================================
// Runs
// ================================================================

func (r *MRPRepository) ListRuns(
	ctx context.Context, db *sql.DB, f mrp.RunFilter,
) ([]*mrp.MRPRun, int, error) {

	var conditions []string
	var args []any
	idx := 1

	if f.Status != nil {
		conditions = append(conditions, fmt.Sprintf("status = $%d", idx))
		args = append(args, *f.Status)
		idx++
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count
	var total int
	countQ := fmt.Sprintf(`SELECT count(*) FROM mrp_runs %s`, where)
	if err := db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count mrp runs: %w", err)
	}

	// List
	limit, offset := normalizePage(f.Limit, f.Offset)
	listQ := fmt.Sprintf(`
		SELECT id, run_number, run_date, planning_horizon_days,
		       planned_from_date, planned_to_date, status,
		       started_at, completed_at, duration_ms,
		       orders_processed, products_calculated,
		       recommendations_generated, total_value, error_message, created_by
		FROM mrp_runs %s
		ORDER BY run_date DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, listQ, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list mrp runs: %w", err)
	}
	defer rows.Close()

	var runs []*mrp.MRPRun
	for rows.Next() {
		run, err := scanMRPRun(rows)
		if err != nil {
			return nil, 0, err
		}
		runs = append(runs, run)
	}
	return runs, total, rows.Err()
}

func (r *MRPRepository) GetRunByID(
	ctx context.Context, db *sql.DB, id uuid.UUID,
) (*mrp.MRPRun, error) {
	return scanMRPRun(db.QueryRowContext(ctx, `
		SELECT id, run_number, run_date, planning_horizon_days,
		       planned_from_date, planned_to_date, status,
		       started_at, completed_at, duration_ms,
		       orders_processed, products_calculated,
		       recommendations_generated, total_value, error_message, created_by
		FROM mrp_runs WHERE id = $1
	`, id))
}

type mrpRowScanner interface{ Scan(dest ...any) error }

func scanMRPRun(row mrpRowScanner) (*mrp.MRPRun, error) {
	var run mrp.MRPRun
	var completedAt sql.NullTime
	var duration sql.NullInt64
	var errMsg sql.NullString

	err := row.Scan(
		&run.ID, &run.RunNumber, &run.RunDate, &run.PlanningHorizonDays,
		&run.PlannedFromDate, &run.PlannedToDate, &run.Status,
		&run.StartedAt, &completedAt, &duration,
		&run.OrdersProcessed, &run.ProductsCalculated,
		&run.RecommendationsGenerated, &run.TotalValue, &errMsg, &run.CreatedBy,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, mrp.ErrRunNotFound
		}
		return nil, err
	}
	if completedAt.Valid {
		run.CompletedAt = &completedAt.Time
	}
	run.DurationMs = duration.Int64
	run.ErrorMessage = errMsg.String
	return &run, nil
}

// ================================================================
// Requirements (paged)
// ================================================================

func (r *MRPRepository) GetRequirementsPaged(
	ctx context.Context, db *sql.DB, runID uuid.UUID, productID *uuid.UUID, limit, offset int,
) ([]*mrp.MRPRequirement, int, error) {

	conditions := []string{"run_id = $1"}
	args := []any{runID}
	idx := 2

	if productID != nil {
		conditions = append(conditions, fmt.Sprintf("product_id = $%d", idx))
		args = append(args, *productID)
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")

	var total int
	if err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT count(*) FROM mrp_requirements %s`, where), args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count requirements: %w", err)
	}

	limit, offset = normalizePage(limit, offset)
	query := fmt.Sprintf(`
		SELECT id, run_id, product_id, uom_id, bom_level, parent_product_id,
		       requirement_type, gross_qty, on_hand_qty, incoming_qty,
		       reserved_qty, net_qty, need_by_date, earliest_order_date,
		       demand_source, source_order_id, source_details
		FROM mrp_requirements %s
		ORDER BY need_by_date ASC, net_qty DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list requirements: %w", err)
	}
	defer rows.Close()

	var reqs []*mrp.MRPRequirement
	for rows.Next() {
		req, err := scanMRPRequirement(rows)
		if err != nil {
			return nil, 0, err
		}
		reqs = append(reqs, req)
	}
	return reqs, total, rows.Err()
}

func scanMRPRequirement(row mrpRowScanner) (*mrp.MRPRequirement, error) {
	var req mrp.MRPRequirement
	var parentID, sourceOrder sql.NullString
	var earliestOrder sql.NullTime
	var details []byte

	err := row.Scan(
		&req.ID, &req.RunID, &req.ProductID, &req.UOMID, &req.BOMLevel, &parentID,
		&req.RequirementType, &req.GrossQty, &req.OnHandQty, &req.IncomingQty,
		&req.ReservedQty, &req.NetQty, &req.NeedByDate, &earliestOrder,
		&req.DemandSource, &sourceOrder, &details,
	)
	if err != nil {
		return nil, err
	}
	parseNullUUID(&parentID, &req.ParentProductID)
	parseNullUUID(&sourceOrder, &req.SourceOrderID)
	if earliestOrder.Valid {
		req.EarliestOrderDate = &earliestOrder.Time
	}
	if len(details) > 0 {
		_ = json.Unmarshal(details, &req.SourceDetails)
	}
	return &req, nil
}

// ================================================================
// Recommendations (paged)
// ================================================================

func (r *MRPRepository) GetRecommendationsPaged(
	ctx context.Context, db *sql.DB, runID uuid.UUID, status *mrp.RecommendationStatus, limit, offset int,
) ([]*mrp.MRPRecommendation, int, error) {

	conditions := []string{"run_id = $1"}
	args := []any{runID}
	idx := 2

	if status != nil {
		conditions = append(conditions, fmt.Sprintf("status = $%d", idx))
		args = append(args, *status)
		idx++
	}
	where := "WHERE " + strings.Join(conditions, " AND ")

	var total int
	if err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT count(*) FROM mrp_recommendations %s`, where), args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count recommendations: %w", err)
	}

	limit, offset = normalizePage(limit, offset)
	query := fmt.Sprintf(`
		SELECT id, run_id, product_id, uom_id, supplier_id, is_preferred_supplier,
		       total_net_qty, safety_stock_qty, total_to_order,
		       moq, order_multiple, rounded_order_qty,
		       earliest_need_date, latest_order_date, suggested_order_date,
		       lead_time_days, unit_price, currency, total_cost,
		       status, purchase_order_id, requirement_ids, notes,
		       created_at, updated_at, approved_by, approved_at
		FROM mrp_recommendations %s
		ORDER BY suggested_order_date ASC, total_cost DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list recommendations: %w", err)
	}
	defer rows.Close()

	var recs []*mrp.MRPRecommendation
	for rows.Next() {
		rec, err := scanMRPRecommendation(rows)
		if err != nil {
			return nil, 0, err
		}
		recs = append(recs, rec)
	}
	return recs, total, rows.Err()
}

func scanMRPRecommendation(row mrpRowScanner) (*mrp.MRPRecommendation, error) {
	var rec mrp.MRPRecommendation
	var supplierID, purchaseOrderID, approvedBy sql.NullString
	var moq sql.NullFloat64
	var approvedAt sql.NullTime
	var reqIDs pqUUIDArray

	err := row.Scan(
		&rec.ID, &rec.RunID, &rec.ProductID, &rec.UOMID, &supplierID, &rec.IsPreferredSupplier,
		&rec.TotalNetQty, &rec.SafetyStockQty, &rec.TotalToOrder,
		&moq, &rec.OrderMultiple, &rec.RoundedOrderQty,
		&rec.EarliestNeedDate, &rec.LatestOrderDate, &rec.SuggestedOrderDate,
		&rec.LeadTimeDays, &rec.UnitPrice, &rec.Currency, &rec.TotalCost,
		&rec.Status, &purchaseOrderID, &reqIDs, &rec.Notes,
		&rec.CreatedAt, &rec.UpdatedAt, &approvedBy, &approvedAt,
	)
	if err != nil {
		return nil, err
	}
	parseNullUUID(&supplierID, &rec.SupplierID)
	parseNullUUID(&purchaseOrderID, &rec.PurchaseOrderID)
	if moq.Valid {
		rec.MOQ = &moq.Float64
	}
	rec.ApprovedBy = approvedBy.String
	if approvedAt.Valid {
		rec.ApprovedAt = &approvedAt.Time
	}
	rec.RequirementIDs = reqIDs
	return &rec, nil
}

// pqUUIDArray — сканнер для UUID[] (pq.StringArray + конвертация)
type pqUUIDArray []uuid.UUID

func (a *pqUUIDArray) Scan(src any) error {
	var strs pqStringArray
	if err := strs.Scan(src); err != nil {
		return err
	}
	*a = make([]uuid.UUID, 0, len(strs))
	for _, s := range strs {
		if id, err := uuid.Parse(s); err == nil {
			*a = append(*a, id)
		}
	}
	return nil
}

// pqStringArray — минимальный вариант lib/pq StringArray
type pqStringArray []string

func (a *pqStringArray) Scan(src any) error {
	switch v := src.(type) {
	case []byte:
		return a.parse(string(v))
	case string:
		return a.parse(v)
	case nil:
		*a = nil
		return nil
	}
	return fmt.Errorf("cannot scan %T into StringArray", src)
}

func (a *pqStringArray) parse(s string) error {
	s = strings.TrimPrefix(strings.TrimSuffix(s, "}"), "{")
	if s == "" {
		*a = nil
		return nil
	}
	*a = strings.Split(s, ",")
	return nil
}

// ================================================================
// Product params
// ================================================================

func (r *MRPRepository) GetProductParams(
	ctx context.Context, db *sql.DB, productID uuid.UUID,
) (*mrp.MRPProductParams, error) {

	var p mrp.MRPProductParams
	var safetyDays sql.NullInt64
	var reorderPoint, moq, fixedOrder sql.NullFloat64
	var supplierID sql.NullString

	err := db.QueryRowContext(ctx, `
		SELECT id, product_id, safety_stock_qty, safety_stock_days, reorder_point,
		       moq, order_multiple, default_supplier_id, lead_time_days,
		       lot_sizing_strategy, fixed_order_qty,
		       created_at, updated_at, created_by, updated_by
		FROM mrp_product_params WHERE product_id = $1
	`, productID).Scan(
		&p.ID, &p.ProductID, &p.SafetyStockQty, &safetyDays, &reorderPoint,
		&moq, &p.OrderMultiple, &supplierID, &p.LeadTimeDays,
		&p.LotSizingStrategy, &fixedOrder,
		&p.CreatedAt, &p.UpdatedAt, &p.CreatedBy, &p.UpdatedBy,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows // use-case трактует как "нет params → defaults"
		}
		return nil, fmt.Errorf("get mrp params: %w", err)
	}

	if safetyDays.Valid {
		d := int(safetyDays.Int64)
		p.SafetyStockDays = &d
	}
	if reorderPoint.Valid {
		p.ReorderPoint = &reorderPoint.Float64
	}
	if moq.Valid {
		p.MOQ = &moq.Float64
	}
	if fixedOrder.Valid {
		p.FixedOrderQty = &fixedOrder.Float64
	}
	parseNullUUID(&supplierID, &p.DefaultSupplierID)
	return &p, nil
}

func (r *MRPRepository) UpsertProductParams(
	ctx context.Context, db *sql.DB, p *mrp.MRPProductParams,
) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO mrp_product_params
			(id, product_id, safety_stock_qty, safety_stock_days, reorder_point,
			 moq, order_multiple, default_supplier_id, lead_time_days,
			 lot_sizing_strategy, fixed_order_qty, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		ON CONFLICT (product_id) DO UPDATE SET
			safety_stock_qty    = EXCLUDED.safety_stock_qty,
			safety_stock_days   = EXCLUDED.safety_stock_days,
			reorder_point       = EXCLUDED.reorder_point,
			moq                 = EXCLUDED.moq,
			order_multiple      = EXCLUDED.order_multiple,
			default_supplier_id = EXCLUDED.default_supplier_id,
			lead_time_days      = EXCLUDED.lead_time_days,
			lot_sizing_strategy = EXCLUDED.lot_sizing_strategy,
			fixed_order_qty     = EXCLUDED.fixed_order_qty,
			updated_at = now(),
			updated_by = EXCLUDED.updated_by
	`,
		p.ID, p.ProductID, p.SafetyStockQty, p.SafetyStockDays, p.ReorderPoint,
		p.MOQ, p.OrderMultiple, p.DefaultSupplierID, p.LeadTimeDays,
		p.LotSizingStrategy, p.FixedOrderQty, p.UpdatedBy,
	)
	if err != nil {
		return fmt.Errorf("upsert mrp params: %w", err)
	}
	return nil
}
