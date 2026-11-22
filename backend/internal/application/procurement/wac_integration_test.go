//go:build integration

package procurement

import (
	"context"
	"database/sql"
	"math"
	"testing"

	"canning-erp/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ================================================================
// TestWAC_Scenario — сценарий из задачи:
//
//   приход 100@10 → приход 50@20 → WAC = 13.33
//   списание 30    → остаток 120 @ 13.33 (avg НЕ меняется)
//
// Точная математика (NUMERIC(18,6)):
//   1) qty=100, value=1000, avg=10
//   2) qty=150, value=2000, avg=2000/150=13.333333
//   3) issue 30: unit_cost автозаполнен = 13.333333 (BEFORE-триггер);
//      qty=120, value=2000−399.99999=1600.00001, avg=13.333333 (unchanged)
//   «13.33» в задаче — display-округление 13.333333.
// ================================================================

func TestWAC_Scenario(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB
	productID, whID, locID, uomID := setupWACData(t, ctx, db)

	insertMovement := func(mType string, qty, unitCost any, lotID uuid.UUID) {
		t.Helper()
		var costArg any = unitCost
		_, err := db.ExecContext(ctx, `
			INSERT INTO stock_movements
				(movement_type, product_id, lot_id, to_warehouse_id, to_location_id,
				 from_warehouse_id, from_location_id,
				 quantity, uom_id, unit_cost, doc_type, doc_id, created_by)
			VALUES ($1, $2, $3, $4, $5, $4, $5, $6, $7, $8, 'test', $9, 'test')
		`, mType, productID, lotID, whID, locID, qty, uomID, costArg, uuid.New())
		if err != nil {
			t.Fatalf("insert %s movement: %v", mType, err)
		}
	}

	mkLot := func(suffix string) uuid.UUID {
		id := uuid.New()
		_, err := db.ExecContext(ctx, `
			INSERT INTO stock_lots (id, lot_number, product_id, warehouse_id, location_id,
			                        uom_id, qty_received, qty_available, status, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, 1000, 1000, 'active', 't', 't')
		`, id, "WAC-"+suffix, productID, whID, locID, uomID)
		if err != nil {
			t.Fatalf("mkLot: %v", err)
		}
		return id
	}

	assertCosts := func(name string, wantQty, wantAvg, wantValue float64) {
		t.Helper()
		var qty, avg, value float64
		err := db.QueryRowContext(ctx, `
			SELECT total_qty, avg_cost, total_value FROM product_costs WHERE product_id = $1
		`, productID).Scan(&qty, &avg, &value)
		if err != nil {
			t.Fatalf("%s: read product_costs: %v", name, err)
		}
		if math.Abs(qty-wantQty) > 0.001 {
			t.Errorf("%s: total_qty = %v, want %v", name, qty, wantQty)
		}
		if math.Abs(avg-wantAvg) > 0.0001 {
			t.Errorf("%s: avg_cost = %v, want %v", name, avg, wantAvg)
		}
		if math.Abs(value-wantValue) > 0.001 {
			t.Errorf("%s: total_value = %v, want %v", name, value, wantValue)
		}
	}

	// ── 1. Приход 100 @ 10 ──
	insertMovement("receipt", 100, 10.0, mkLot("L1"))
	assertCosts("after receipt 100@10", 100, 10.0, 1000)

	// ── 2. Приход 50 @ 20 → WAC = 13.333333 ──
	insertMovement("receipt", 50, 20.0, mkLot("L2"))
	assertCosts("after receipt 50@20", 150, 13.333333, 2000)

	// ── 3. Списание 30 (unit_cost = NULL → авто-WAC) ──
	issueLot := mkLot("L3")
	insertMovement("issue", 30, nil, issueLot)

	// unit_cost движения = WAC
	var issueCost float64
	err := db.QueryRowContext(ctx, `
		SELECT unit_cost FROM stock_movements
		WHERE movement_type = 'issue' AND lot_id = $1
	`, issueLot).Scan(&issueCost)
	if err != nil {
		t.Fatalf("read issue unit_cost: %v", err)
	}
	if math.Abs(issueCost-13.333333) > 0.0001 {
		t.Fatalf("issue unit_cost = %v, want 13.333333 (WAC)", issueCost)
	}

	// Остаток: 120 @ 13.333333 (avg не изменился — принцип WAC)
	assertCosts("after issue 30", 120, 13.333333, 1600.00001)

	// ── 4. v_stock_valuation ──
	var stockValue float64
	err = db.QueryRowContext(ctx, `
		SELECT stock_value FROM v_stock_valuation WHERE product_id = $1
	`, productID).Scan(&stockValue)
	if err != nil {
		t.Fatalf("v_stock_valuation: %v", err)
	}
	// qty_on_hand=120 (балансы), avg=13.333333 → 1600
	if math.Abs(stockValue-1600.0) > 0.01 {
		t.Fatalf("stock_value = %v, want ~1600", stockValue)
	}
}

// ================================================================
// TestWAC_TransferNeutral — перемещения НЕ влияют на WAC
// ================================================================

func TestWAC_TransferNeutral(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB
	productID, whID, locID, uomID := setupWACData(t, ctx, db)

	lot := uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO stock_lots (id, lot_number, product_id, warehouse_id, location_id,
		                        uom_id, qty_received, qty_available, status, created_by, updated_by)
		VALUES ($1, 'WAC-TR', $2, $3, $4, $5, 100, 100, 'active', 't', 't')
	`, lot, productID, whID, locID, uomID)

	// Приход 100@10
	_, _ = db.ExecContext(ctx, `
		INSERT INTO stock_movements (movement_type, product_id, lot_id, to_warehouse_id,
		                             to_location_id, quantity, uom_id, unit_cost, doc_type, doc_id, created_by)
		VALUES ('receipt', $1, $2, $3, $4, 100, $5, 10.0, 'test', $6, 't')
	`, productID, lot, whID, locID, uomID, uuid.New())

	// transfer_out + transfer_in (unit_cost NULL → заполнится WAC,
	// но product_costs меняться НЕ должен)
	_, _ = db.ExecContext(ctx, `
		INSERT INTO stock_movements (movement_type, product_id, lot_id, from_warehouse_id,
		                             from_location_id, quantity, uom_id, doc_type, doc_id, created_by)
		VALUES ('transfer_out', $1, $2, $3, $4, 40, $5, 'test', $6, 't')
	`, productID, lot, whID, locID, uomID, uuid.New())

	_, _ = db.ExecContext(ctx, `
		INSERT INTO stock_movements (movement_type, product_id, lot_id, to_warehouse_id,
		                             to_location_id, quantity, uom_id, doc_type, doc_id, created_by)
		VALUES ('transfer_in', $1, $2, $3, $4, 40, $5, 'test', $6, 't')
	`, productID, lot, whID, locID, uomID, uuid.New())

	var qty, avg float64
	err := db.QueryRowContext(ctx, `
		SELECT total_qty, avg_cost FROM product_costs WHERE product_id = $1
	`, productID).Scan(&qty, &avg)
	if err != nil {
		t.Fatal(err)
	}
	if qty != 100 || math.Abs(avg-10.0) > 0.0001 {
		t.Fatalf("transfer must not change WAC: qty=%v avg=%v, want 100/10", qty, avg)
	}
}

// ================================================================
// TestWAC_IssueWithoutReceipt — нет WAC → unit_cost остаётся NULL
// ================================================================

func TestWAC_IssueWithoutReceipt(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB
	productID, whID, locID, uomID := setupWACData(t, ctx, db)

	lot := uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO stock_lots (id, lot_number, product_id, warehouse_id, location_id,
		                        uom_id, qty_received, qty_available, status, created_by, updated_by)
		VALUES ($1, 'WAC-NOREC', $2, $3, $4, $5, 50, 50, 'active', 't', 't')
	`, lot, productID, whID, locID, uomID)

	_, _ = db.ExecContext(ctx, `
		INSERT INTO stock_movements (movement_type, product_id, lot_id, from_warehouse_id,
		                             from_location_id, quantity, uom_id, doc_type, doc_id, created_by)
		VALUES ('issue', $1, $2, $3, $4, 10, $5, 'test', $6, 't')
	`, productID, lot, whID, locID, uomID, uuid.New())

	var unitCost sql.NullFloat64
	err := db.QueryRowContext(ctx, `
		SELECT unit_cost FROM stock_movements WHERE lot_id = $1 AND movement_type = 'issue'
	`, lot).Scan(&unitCost)
	if err != nil {
		t.Fatal(err)
	}
	if unitCost.Valid {
		t.Fatalf("unit_cost must stay NULL without prior receipt, got %v", unitCost.Float64)
	}

	// product_costs не создан
	var count int
	_ = db.QueryRowContext(ctx,
		`SELECT count(*) FROM product_costs WHERE product_id = $1`, productID,
	).Scan(&count)
	if count != 0 {
		t.Fatalf("product_costs must not exist, got %d rows", count)
	}
}

// ================================================================
// Хелперы
// ================================================================

func setupWACData(t *testing.T, ctx context.Context, db *sql.DB,
) (productID, whID, locID, uomID uuid.UUID) {
	t.Helper()

	catID := uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO uom_categories (id, code, name, created_by, updated_by)
		VALUES ($1, 'mass', 'Масса', 't', 't')`, catID)

	uomID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO uom_units (id, category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
		VALUES ($1, $2, 'kg', 'Кг', 'кг', true, 1.0, 't', 't')`, uomID, catID)

	whID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO warehouses (id, code, name, warehouse_type, is_active, created_by, updated_by)
		VALUES ($1, 'WH-WAC', 'WAC WH', 'raw_materials', true, 't', 't')`, whID)

	locID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO storage_locations (id, warehouse_id, code, name, location_type, temp_class, is_active, created_by, updated_by)
		VALUES ($1, $2, 'A-01', 'A', 'rack', 'ambient', true, 't', 't')`, locID, whID)

	productID = uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO products (id, sku, name, product_type, status, base_uom_id, inventory_uom_id,
		                      storage_temp_class, created_by, updated_by)
		VALUES ($1, 'WAC-001', 'WAC Test Product', 'raw_material', 'active', $2, $2, 'ambient', 't', 't')
	`, productID, uomID)
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}
	return
}