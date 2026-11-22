//go:build integration

package production

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	domainProd "canning-erp/internal/domain/production"
	"canning-erp/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ================================================================
// TestCancelOrder — table-driven: снятие резервов
// ================================================================

func TestCancelOrder(t *testing.T) {
	type lotSetup struct {
		lotNumber  string
		qtyAvail   float64
		qtyReserve float64
	}

	tests := []struct {
		name        string
		lots        []lotSetup
		orderStatus string // стартовый статус заказа
		wantErr     error
	}{
		{
			name: "reservations_fully_released",
			lots: []lotSetup{
				{lotNumber: "L-001", qtyAvail: 100, qtyReserve: 40},
				{lotNumber: "L-002", qtyAvail: 50, qtyReserve: 20},
			},
			orderStatus: "planned",
			wantErr:     nil,
		},
		{
			name: "no_reservations_cancel_still_works",
			lots: []lotSetup{
				{lotNumber: "L-001", qtyAvail: 100, qtyReserve: 0},
			},
			orderStatus: "draft", // draft не резервирует — cancel без резервов
			wantErr:     nil,
		},
		{
			name:        "cancel_completed_fails",
			lots:        nil,
			orderStatus: "completed",
			wantErr:     domainProd.ErrInvalidTransition,
		},
		{
			name:        "cancel_cancelled_fails",
			lots:        nil,
			orderStatus: "cancelled",
			wantErr:     domainProd.ErrInvalidTransition,
		},
		{
			name: "cancel_in_progress_releases_reservations",
			lots: []lotSetup{
				{lotNumber: "L-001", qtyAvail: 100, qtyReserve: 60},
			},
			orderStatus: "in_progress",
			wantErr:     nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testDB := postgres.SetupTestDB(t)
			defer testDB.Teardown()
			ctx := context.Background()
			db := testDB.DB

			productID, whID, locID, uomID := setupProductionData(t, ctx, db)
			lifecycleRepo := postgres.NewProductionLifecycleRepo()
			uc := NewOrderLifecycleUseCase(&lifecycleRepoAdapter{lifecycleRepo}, nil)

			// Заказ в нужном статусе
			orderID := createOrderWithStatus(t, ctx, db, productID, uomID, tc.orderStatus)

			// Партии + строки резервов + qty_reserved
			for _, ls := range tc.lots {
				lotID := createLot(t, ctx, db, ls.lotNumber, productID, whID, locID, uomID,
					ls.qtyAvail, ls.qtyReserve)

				// Маппинг заказ → резерв (как это делает PlanOrder)
				_, err := db.ExecContext(ctx, `
					INSERT INTO production_order_reservations
						(id, order_id, lot_id, product_id, quantity, created_by)
					VALUES ($1, $2, $3, $4, $5, 'test')
				`, uuid.New(), orderID, lotID, productID, ls.qtyReserve)
				if err != nil {
					t.Fatalf("insert reservation: %v", err)
				}
			}

			// ── Выполнение ──
			err := uc.CancelOrder(ctx, db, orderID, "admin", "test cancel")

			if tc.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tc.wantErr)
				}
				if !containsDomainErr(err, tc.wantErr) {
					t.Fatalf("expected %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// ── Проверки ──
			// 1. Статус заказа
			var status string
			_ = db.QueryRowContext(ctx,
				`SELECT status::text FROM production_orders WHERE id = $1`, orderID,
			).Scan(&status)
			if status != "cancelled" {
				t.Fatalf("order status: got %s, want cancelled", status)
			}

			// 2. Резервы сняты (qty_reserved = 0 у всех партий заказа)
			var unreleased int
			_ = db.QueryRowContext(ctx, `
				SELECT count(*) FROM stock_lots sl
				JOIN production_order_reservations r ON r.lot_id = sl.id
				WHERE r.order_id = $1 AND sl.qty_reserved > 0
			`, orderID).Scan(&unreleased)
			if unreleased != 0 {
				t.Fatalf("%d lots still have reserved qty after cancel", unreleased)
			}

			// 3. Строки резерва помечены released_at
			var activeRes int
			_ = db.QueryRowContext(ctx, `
				SELECT count(*) FROM production_order_reservations
				WHERE order_id = $1 AND released_at IS NULL
			`, orderID).Scan(&activeRes)
			if activeRes != 0 {
				t.Fatalf("%d reservation rows still active", activeRes)
			}

			// 4. qty_available НЕ изменился (снятие резерва ≠ списание)
			for _, ls := range tc.lots {
				var avail float64
				_ = db.QueryRowContext(ctx, `
					SELECT qty_available FROM stock_lots
					WHERE lot_number = $1 AND warehouse_id = $2
				`, ls.lotNumber, whID).Scan(&avail)
				if avail != ls.qtyAvail {
					t.Fatalf("lot %s qty_available: got %.3f, want %.3f (cancel must not change availability)",
						ls.lotNumber, avail, ls.qtyAvail)
				}
			}

			// 5. Событие записано
			var events int
			_ = db.QueryRowContext(ctx, `
				SELECT count(*) FROM production_order_events
				WHERE order_id = $1 AND to_status = 'cancelled'
			`, orderID).Scan(&events)
			if events != 1 {
				t.Fatalf("expected 1 cancel event, got %d", events)
			}
		})
	}
}

// ================================================================
// TestCancelOrder_ReservationCorrupted — недостаток резерва
//
// Сценарий: qty_reserved в stock_lots МЕНЬШЕ, чем запись в
// production_order_reservations (повреждение данных / частичный
// сбой). ReleaseReservation обязан отклонить транзакцию целиком —
// заказ НЕ переходит в cancelled, reserves остаются нетронутыми.
// ================================================================

func TestCancelOrder_ReservationCorrupted(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()
	ctx := context.Background()
	db := testDB.DB

	productID, whID, locID, uomID := setupProductionData(t, ctx, db)
	lifecycleRepo := postgres.NewProductionLifecycleRepo()
	uc := NewOrderLifecycleUseCase(&lifecycleRepoAdapter{lifecycleRepo}, nil)

	orderID := createOrderWithStatus(t, ctx, db, productID, uomID, "planned")

	// Партия: reserved = 10, но запись говорит 40 (повреждение)
	lotID := createLot(t, ctx, db, "L-CORRUPT", productID, whID, locID, uomID, 100, 10)
	_, _ = db.ExecContext(ctx, `
		INSERT INTO production_order_reservations
			(id, order_id, lot_id, product_id, quantity, created_by)
		VALUES ($1, $2, $3, $4, 40, 'test')
	`, uuid.New(), orderID, lotID, productID)

	err := uc.CancelOrder(ctx, db, orderID, "admin", "corruption test")
	if err == nil {
		t.Fatal("expected error when reservation qty insufficient, got nil")
	}
	if !containsDomainErr(err, domainProd.ErrReservationInsufficient) {
		t.Fatalf("expected ErrReservationInsufficient, got %v", err)
	}

	// Транзакция откачена: статус заказа НЕ изменился
	var status string
	_ = db.QueryRowContext(ctx,
		`SELECT status::text FROM production_orders WHERE id = $1`, orderID,
	).Scan(&status)
	if status != "planned" {
		t.Fatalf("order must remain planned on failed cancel, got %s", status)
	}

	// Резерв НЕ тронут (10 остался 10)
	var reserved float64
	_ = db.QueryRowContext(ctx,
		`SELECT qty_reserved FROM stock_lots WHERE id = $1`, lotID,
	).Scan(&reserved)
	if reserved != 10 {
		t.Fatalf("reservation must be untouched on rollback: got %.3f, want 10", reserved)
	}
}

// ================================================================
// TestCancelOrder_ConcurrentCancel — race: два параллельных cancel
//
// Ожидание: ровно один успешен (второй — ErrInvalidTransition,
// т.к. заказ уже cancelled). Резервы сняты РОВНО один раз
// (qty_reserved не ушёл в минус).
// ================================================================

func TestCancelOrder_ConcurrentCancel(t *testing.T) {
	testDB := postgres.SetupTestDB(t)
	defer testDB.Teardown()
	ctx := context.Background()
	db := testDB.DB

	productID, whID, locID, uomID := setupProductionData(t, ctx, db)
	lifecycleRepo := postgres.NewProductionLifecycleRepo()
	uc := NewOrderLifecycleUseCase(&lifecycleRepoAdapter{lifecycleRepo}, nil)

	orderID := createOrderWithStatus(t, ctx, db, productID, uomID, "planned")

	// Одна партия с резервом 50
	lotID := createLot(t, ctx, db, "L-RACE", productID, whID, locID, uomID, 100, 50)
	_, _ = db.ExecContext(ctx, `
		INSERT INTO production_order_reservations
			(id, order_id, lot_id, product_id, quantity, created_by)
		VALUES ($1, $2, $3, $4, 50, 'test')
	`, uuid.New(), orderID, lotID, productID)

	const goroutines = 2
	results := make(chan error, goroutines)

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- uc.CancelOrder(ctx, db, orderID, "admin", "race test")
		}()
	}
	wg.Wait()
	close(results)

	var successCount, failCount int
	for err := range results {
		if err == nil {
			successCount++
		} else {
			failCount++
		}
	}

	if successCount != 1 {
		t.Fatalf("expected exactly 1 successful cancel, got %d (failed=%d)",
			successCount, failCount)
	}

	// Резерв снят ровно один раз: 0, не -50
	var reserved float64
	_ = db.QueryRowContext(ctx,
		`SELECT qty_reserved FROM stock_lots WHERE id = $1`, lotID,
	).Scan(&reserved)
	if reserved != 0 {
		t.Fatalf("qty_reserved after concurrent cancel: got %.3f, want 0 (double-release!)", reserved)
	}
	if reserved < 0 {
		t.Fatalf("NEGATIVE reservation: %.3f — CHECK constraint bypassed", reserved)
	}

	t.Logf("concurrent cancel passed: %d success, %d rejected", successCount, failCount)
}

// ================================================================
// Хелперы
// ================================================================

func setupProductionData(t *testing.T, ctx context.Context, db *sql.DB,
) (productID, whID, locID, uomID uuid.UUID) {
	t.Helper()

	catID := uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO uom_categories (id, code, name, created_by, updated_by)
		VALUES ($1, 'mass', 'Масса', 't', 't') ON CONFLICT DO NOTHING
	`, catID)

	uomID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO uom_units (id, category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
		VALUES ($1, $2, 'kg', 'Килограмм', 'кг', true, 1.0, 't', 't')
	`, uomID, catID)

	whID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO warehouses (id, code, name, warehouse_type, is_active, created_by, updated_by)
		VALUES ($1, 'WH-T', 'Test WH', 'raw_materials', true, 't', 't')
	`, whID)

	locID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO storage_locations (id, warehouse_id, code, name, location_type, temp_class, is_active, created_by, updated_by)
		VALUES ($1, $2, 'A-01', 'A', 'rack', 'ambient', true, 't', 't')
	`, locID, whID)

	productID = uuid.New()
	_, _ = db.ExecContext(ctx, `
		INSERT INTO products (id, sku, name, product_type, status, base_uom_id, inventory_uom_id,
		                      storage_temp_class, created_by, updated_by)
		VALUES ($1, 'FG-CANCEL-001', 'Cancel Test Product', 'finished_good', 'active', $2, $2, 'ambient', 't', 't')
	`, productID, uomID)

	return productID, whID, locID, uomID
}

func createOrderWithStatus(t *testing.T, ctx context.Context, db *sql.DB,
	productID, uomID uuid.UUID, status string,
) uuid.UUID {
	t.Helper()

	orderID := uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO production_orders
			(id, order_number, product_id, planned_qty, uom_id, status, created_by, updated_by)
		VALUES ($1, $2, $3, 100, $4, $5::production_order_status, 't', 't')
	`, orderID, "PO-CANCEL-"+orderID.String()[:8], productID, uomID, status)
	if err != nil {
		t.Fatalf("insert order: %v", err)
	}
	return orderID
}

func createLot(t *testing.T, ctx context.Context, db *sql.DB,
	lotNumber string, productID, whID, locID, uomID uuid.UUID,
	qtyAvail, qtyReserve float64,
) uuid.UUID {
	t.Helper()

	lotID := uuid.New()
	_, err := db.ExecContext(ctx, `
		INSERT INTO stock_lots
			(id, lot_number, product_id, warehouse_id, location_id, uom_id,
			 qty_received, qty_available, qty_reserved, status, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8, 'active', 't', 't')
	`, lotID, lotNumber, productID, whID, locID, uomID, qtyAvail, qtyReserve)
	if err != nil {
		t.Fatalf("insert lot %s: %v", lotNumber, err)
	}
	return lotID
}

// lifecycleRepoAdapter — минимальный адаптер для use-case
// (полный Repository не нужен для lifecycle-тестов)
type lifecycleRepoAdapter struct {
	*postgres.ProductionLifecycleRepo
}

func containsDomainErr(err, target error) bool {
	for e := err; e != nil; {
		if e == target {
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := e.(unwrapper)
		if !ok {
			return false
		}
		e = u.Unwrap()
	}
	return false
}