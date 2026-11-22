//go:build integration

package report

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domainReport "canning-erp/internal/domain/report"
	"canning-erp/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ================================================================
// TestTraceability_FullCycle — полный производственный цикл:
//
//   1. Приёмка сырья: томаты (партия RAW-T1, поставщик AgroTrade)
//   2. Приёмка сырья: соль (партия RAW-S1, поставщик SaltCo)
//   3. Производственный заказ PO-1 (томатная паста 1000 банок)
//   4. material_consumptions: RAW-T1 → PO-1, RAW-S1 → PO-1
//   5. ГП на склад: партия FG-1 (production_order_id = PO-1)
//   6. Отгрузка: FG-1 → клиент RetailX (issue, reason=sale)
//
// Проверки:
//   FORWARD(RAW-T1)  → содержит FG-1, клиента RetailX
//   BACKWARD(FG-1)   → содержит RAW-T1 + AgroTrade, RAW-S1 + SaltCo
// ================================================================

func TestTraceability_FullCycle(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()

	ctx := context.Background()
	db := testDB.DB

	// ── Setup: мастер-данные ──
	uomID, whID, locID := setupTraceMasterData(t, ctx, db)
	tomatoID, saltID, pasteID := setupTraceProducts(t, ctx, db, uomID)
	supplierAgro, supplierSalt := setupTraceSuppliers(t, ctx, db)
	customerRetail := setupTraceCustomer(t, ctx, db)

	// ── 1-2. Приёмка сырья ──
	rawT1 := createTraceLot(t, ctx, db, "RAW-T1", tomatoID, whID, locID, uomID,
		500, supplierAgro, "AGRO-LOT-77", "CERT-AGRO-001")
	rawS1 := createTraceLot(t, ctx, db, "RAW-S1", saltID, whID, locID, uomID,
		50, supplierSalt, "SALT-LOT-42", "CERT-SALT-002")

	// ── 3. Производственный заказ ──
	orderID := uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO production_orders
			(id, order_number, order_date, product_id, planned_qty, uom_id,
			 status, actual_qty, created_by, updated_by)
		VALUES ($1, 'PO-TRACE-001', CURRENT_DATE, $2, 1000, $3,
		        'completed', 1000, 'test', 'test')
	`, orderID, pasteID, uomID)
	if err != nil {
		t.Fatalf("insert order: %v", err)
	}

	// ── 4. Списание сырья (material_consumptions) ──
	insertConsumption(t, ctx, db, orderID, rawT1, tomatoID, 480)
	insertConsumption(t, ctx, db, orderID, rawS1, saltID, 15)

	// ── 5. ГП на склад ──
	fg1 := uuid.New()
	_, err = db.ExecContext(ctx, `
		INSERT INTO stock_lots
			(id, lot_number, product_id, warehouse_id, location_id, uom_id,
			 qty_received, qty_available, qty_reserved,
			 production_date, expiry_date, status, production_order_id,
			 created_by, updated_by)
		VALUES ($1, 'FG-TRACE-1', $2, $3, $4, $5, 1000, 1000, 0,
		        CURRENT_DATE, CURRENT_DATE + 365, 'active', $6, 'test', 'test')
	`, fg1, pasteID, whID, locID, uomID, orderID)
	if err != nil {
		t.Fatalf("insert FG lot: %v", err)
	}

	// ── 6. Отгрузка клиенту ──
	issueDocID := uuid.New()
	_, err = db.ExecContext(ctx, `
		INSERT INTO issue_documents
			(id, doc_number, doc_date, warehouse_id, status, issue_reason,
			 customer_id, created_by, updated_by)
		VALUES ($1, 'ISS-TRACE-001', CURRENT_DATE, $2, 'confirmed', 'sale',
		        $3, 'test', 'test')
	`, issueDocID, whID, customerRetail)
	if err != nil {
		t.Fatalf("insert issue doc: %v", err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO stock_movements
			(movement_type, product_id, lot_id, from_warehouse_id, from_location_id,
			 quantity, uom_id, doc_type, doc_id, doc_number, created_by)
		VALUES ('issue', $1, $2, $3, $4, 600, $5, 'issue', $6, 'ISS-TRACE-001', 'test')
	`, pasteID, fg1, whID, locID, uomID, issueDocID)
	if err != nil {
		t.Fatalf("insert issue movement: %v", err)
	}

	// ══════════════════════════════════════════════════════════
	// ПРОВЕРКИ
	// ══════════════════════════════════════════════════════════

	repo := postgres.NewTraceabilityRepository()
	svc := NewTraceabilityService(repo, nil)

	// ── FORWARD: RAW-T1 → FG-1 → RetailX ──
	t.Run("forward_from_raw_tomato", func(t *testing.T) {
		result, err := svc.Trace(ctx, db, rawT1, domainReport.TraceForward)
		if err != nil {
			t.Fatalf("trace forward: %v", err)
		}

		// Стартовая партия
		if result.StartLot.LotNumber != "RAW-T1" {
			t.Fatalf("start lot: got %s, want RAW-T1", result.StartLot.LotNumber)
		}

		// FG-1 в результатах
		fgFound := false
		customerFound := false
		for _, n := range result.Nodes {
			if n.LotID == fg1 {
				fgFound = true
			}
			if n.ShippedToCustomer == "RetailX Ltd" {
				customerFound = true
				if n.IssueDocNumber != "ISS-TRACE-001" {
					t.Fatalf("issue doc: got %s, want ISS-TRACE-001", n.IssueDocNumber)
				}
			}
		}
		if !fgFound {
			t.Fatal("FORWARD(RAW-T1): FG-TRACE-1 lot not found in results")
		}
		if !customerFound {
			t.Fatal("FORWARD(RAW-T1): customer RetailX not found in results")
		}
	})

	// ── BACKWARD: FG-1 → RAW-T1 (AgroTrade) + RAW-S1 (SaltCo) ──
	t.Run("backward_from_fg", func(t *testing.T) {
		result, err := svc.Trace(ctx, db, fg1, domainReport.TraceBackward)
		if err != nil {
			t.Fatalf("trace backward: %v", err)
		}

		if result.StartLot.LotNumber != "FG-TRACE-1" {
			t.Fatalf("start lot: got %s, want FG-TRACE-1", result.StartLot.LotNumber)
		}

		// Оба сырья найдены
		tomatoFound, saltFound := false, false
		agroFound, saltSupplierFound := false, false

		for _, n := range result.Nodes {
			if n.LotID == rawT1 {
				tomatoFound = true
				if n.SupplierName == "AgroTrade Ltd" {
					agroFound = true
					if n.SupplierLot != "AGRO-LOT-77" {
						t.Fatalf("supplier lot: got %s, want AGRO-LOT-77", n.SupplierLot)
					}
					if n.QualityCertificate != "CERT-AGRO-001" {
						t.Fatalf("quality cert: got %s, want CERT-AGRO-001", n.QualityCertificate)
					}
				}
			}
			if n.LotID == rawS1 {
				saltFound = true
				if n.SupplierName == "SaltCo Ltd" {
					saltSupplierFound = true
				}
			}
		}

		if !tomatoFound {
			t.Fatal("BACKWARD(FG-1): RAW-T1 not found")
		}
		if !saltFound {
			t.Fatal("BACKWARD(FG-1): RAW-S1 not found")
		}
		if !agroFound {
			t.Fatal("BACKWARD(FG-1): supplier AgroTrade not found")
		}
		if !saltSupplierFound {
			t.Fatal("BACKWARD(FG-1): supplier SaltCo not found")
		}
	})

	// ── Изоляция: партия другого заказа НЕ попадает в трассировку ──
	t.Run("isolation_unrelated_lot", func(t *testing.T) {
		// Несвязанная партия
		unrelated := createTraceLot(t, ctx, db, "RAW-UNRELATED", tomatoID, whID, locID, uomID,
			100, supplierAgro, "UNRELATED-1", "")

		result, err := svc.Trace(ctx, db, unrelated, domainReport.TraceForward)
		if err != nil {
			t.Fatalf("trace: %v", err)
		}

		// Только сама партия (depth 0), без FG-1
		for _, n := range result.Nodes {
			if n.LotID == fg1 {
				t.Fatal("unrelated lot must NOT trace to FG-1")
			}
		}
		if result.TotalNodes > 1 {
			t.Fatalf("unrelated lot: expected 1 node, got %d", result.TotalNodes)
		}
	})
}

// ================================================================
// Хелперы
// ================================================================

func setupTraceMasterData(t *testing.T, ctx context.Context, db *sql.DB) (uomID, whID, locID uuid.UUID) {
	t.Helper()

	catID := uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO uom_categories (id, code, name, created_by, updated_by)
		VALUES ($1, 'mass', 'Масса', 't', 't')
	`, catID)

	uomID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO uom_units (id, category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
		VALUES ($1, $2, 'kg', 'Килограмм', 'кг', true, 1.0, 't', 't')
	`, uomID, catID)

	whID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO warehouses (id, code, name, warehouse_type, is_active, created_by, updated_by)
		VALUES ($1, 'WH-TR', 'Trace WH', 'raw_materials', true, 't', 't')
	`, whID)

	locID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO storage_locations (id, warehouse_id, code, name, location_type, temp_class, is_active, created_by, updated_by)
		VALUES ($1, $2, 'A-01', 'A', 'rack', 'ambient', true, 't', 't')
	`, locID, whID)

	return uomID, whID, locID
}

func setupTraceProducts(t *testing.T, ctx context.Context, db *sql.DB, uomID uuid.UUID) (tomato, salt, paste uuid.UUID) {
	t.Helper()

	mk := func(sku, name, ptype string, shelf *int) uuid.UUID {
		id := uuid.New()
		var shelfArg any
		if shelf != nil {
			shelfArg = *shelf
		}
		_, err := db.ExecContext(ctx, `
			INSERT INTO products (id, sku, name, product_type, status, base_uom_id, inventory_uom_id,
			                      storage_temp_class, shelf_life_days, created_by, updated_by)
			VALUES ($1, $2, $3, $4, 'active', $5, $5, 'ambient', $6, 't', 't')
		`, id, sku, name, ptype, uomID, shelfArg)
		if err != nil {
			t.Fatalf("insert product %s: %v", sku, err)
		}
		return id
	}

	tomato = mk("TR-TOM", "Томаты", "raw_material", nil)
	salt = mk("TR-SALT", "Соль", "raw_material", nil)
	shelf := 365
	paste = mk("TR-PASTE", "Томатная паста 320мл", "finished_good", &shelf)

	return tomato, salt, paste
}

func setupTraceSuppliers(t *testing.T, ctx context.Context, db *sql.DB) (agro, saltCo uuid.UUID) {
	t.Helper()

	mk := func(code, name string) uuid.UUID {
		id := uuid.New()
		_, err := db.ExecContext(ctx, `
			INSERT INTO suppliers (id, code, name, status, contact_email, created_by, updated_by)
			VALUES ($1, $2, $3, 'active', $4, 't', 't')
		`, id, code, name, "sup@"+code+".com")
		if err != nil {
			t.Fatalf("insert supplier %s: %v", code, err)
		}
		return id
	}

	return mk("AGRO", "AgroTrade Ltd"), mk("SALTCO", "SaltCo Ltd")
}

func setupTraceCustomer(t *testing.T, ctx context.Context, db *sql.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO customers (id, code, name, status, contact_email, created_by, updated_by)
		VALUES ($1, 'RETAILX', 'RetailX Ltd', 'active', 'orders@retailx.com', 't', 't')
	`, id)
	if err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	return id
}

func createTraceLot(t *testing.T, ctx context.Context, db *sql.DB,
	lotNumber string, productID, whID, locID, uomID uuid.UUID,
	qty float64, supplierID uuid.UUID, supplierLot, cert string,
) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO stock_lots
			(id, lot_number, product_id, warehouse_id, location_id, uom_id,
			 qty_received, qty_available, qty_reserved,
			 supplier_id, supplier_lot, quality_certificate, status,
			 created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, 0,
		        $8, $9, $10, 'active', 't', 't')
	`, id, lotNumber, productID, whID, locID, uomID, qty, supplierID, supplierLot, cert)
	if err != nil {
		t.Fatalf("insert lot %s: %v", lotNumber, err)
	}
	return id
}

func insertConsumption(t *testing.T, ctx context.Context, db *sql.DB,
	orderID, lotID, productID uuid.UUID, qty float64,
) {
	t.Helper()
	_, err := db.ExecContext(ctx, `
		INSERT INTO material_consumptions
			(id, order_id, product_id, lot_id, quantity, uom_id, consumption_type, created_by)
		VALUES ($1, $2, $3, $4, $5,
		        (SELECT uom_id FROM stock_lots WHERE id = $4),
		        'standard', 'test')
	`, uuid.New(), orderID, productID, lotID, qty)
	if err != nil {
		t.Fatalf("insert consumption: %v", err)
	}
}