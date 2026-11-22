package inventory

import (
	"testing"
	"time"

	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

// ================================================================
// TestDistributeFEFO — table-driven тесты для ядра FEFO-алгоритма
// ================================================================

func TestDistributeFEFO(t *testing.T) {
	now := time.Now()
	productID := uuid.New()
	whID := uuid.New()
	uomID := uuid.New()

	// Хелпер: создание партии
	mkLot := func(id uuid.UUID, lotNum string, qty float64, expiry *time.Time, received time.Time, status domainInv.LotStatus) *domainInv.StockLot {
		return &domainInv.StockLot{
			ID:           id,
			LotNumber:    lotNum,
			ProductID:    productID,
			WarehouseID:  whID,
			UOMID:        uomID,
			QtyAvailable: qty,
			ExpiryDate:   expiry,
			ReceivedAt:   received,
			Status:       status,
		}
	}

	// Хелпер: проверка суммы аллокаций
	totalAllocated := func(r *domainInv.FEFOResult) float64 {
		var sum float64
		for _, a := range r.Allocations {
			sum += a.Quantity
		}
		return sum
	}

	tests := []struct {
		name           string
		lots           []*domainInv.StockLot
		requestedQty   float64
		nearExpiryDays int
		allowExpired   bool
		allowNearExp   bool
		wantAllocated  float64
		wantErr        error
		wantAllocCount int
		wantWarnings   int // минимальное количество warnings
	}{
		// ─── TC1: Простое списание из одной партии ───
		{
			name: "single_lot_full_allocation",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-001", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -5), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 1,
			wantWarnings:   0,
		},

		// ─── TC2: Полное списание одной партии ───
		{
			name: "single_lot_complete_depletion",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-001", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -5), domainInv.LotActive),
			},
			requestedQty:   100,
			nearExpiryDays: 7,
			wantAllocated:  100,
			wantAllocCount: 1,
			wantWarnings:   0,
		},

		// ─── TC3: Дробление — нужно 2 партии ───
		{
			name: "split_across_two_lots_fefo_order",
			lots: []*domainInv.StockLot{
				// L-001 истекает раньше → должен быть первым
				mkLot(uuid.New(), "L-001", 30, ptrTime(now.AddDate(0, 0, 10)), now.AddDate(0, 0, -5), domainInv.LotActive),
				// L-002 истекает позже → второй
				mkLot(uuid.New(), "L-002", 50, ptrTime(now.AddDate(0, 0, 60)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 2, // 30 из L-001 + 20 из L-002
			wantWarnings:   0,
		},

		// ─── TC4: FEFO-порядок — ближайший срок первый ───
		{
			name: "fefo_order_nearest_expiry_first",
			lots: []*domainInv.StockLot{
				// L-002 получен раньше, но срок дальше → должен быть ВТОРЫМ
				mkLot(uuid.New(), "L-002", 100, ptrTime(now.AddDate(0, 0, 60)), now.AddDate(0, 0, -10), domainInv.LotActive),
				// L-001 получен позже, но срок ближе → должен быть ПЕРВЫМ
				mkLot(uuid.New(), "L-001", 100, ptrTime(now.AddDate(0, 0, 10)), now.AddDate(0, 0, -5), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 1, // Все 50 из L-001 (ближайший срок)
		},

		// ─── TC5: Недостаточно остатка ───
		{
			name: "insufficient_stock",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-001", 30, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -5), domainInv.LotActive),
				mkLot(uuid.New(), "L-002", 20, ptrTime(now.AddDate(0, 0, 60)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   100,
			nearExpiryDays: 7,
			wantAllocated:  0,
			wantErr:        domainInv.ErrFEFOInsufficientStock,
			wantAllocCount: 0,
		},

		// ─── TC6: Истёкшая партия пропускается ───
		{
			name: "expired_lot_skipped",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-EXP", 100, ptrTime(now.AddDate(0, 0, -5)), now.AddDate(0, 0, -30), domainInv.LotActive),
				mkLot(uuid.New(), "L-OK", 50, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   40,
			nearExpiryDays: 7,
			allowExpired:   false,
			wantAllocated:  40,
			wantAllocCount: 1, // Только из L-OK
			wantWarnings:   1, // Warning о пропущенной L-EXP
		},

		// ─── TC7: Все партии истекли ───
		{
			name: "all_lots_expired",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-EXP1", 100, ptrTime(now.AddDate(0, 0, -5)), now.AddDate(0, 0, -30), domainInv.LotActive),
				mkLot(uuid.New(), "L-EXP2", 50, ptrTime(now.AddDate(0, 0, -10)), now.AddDate(0, 0, -40), domainInv.LotActive),
			},
			requestedQty:   40,
			nearExpiryDays: 7,
			allowExpired:   false,
			wantErr:        domainInv.ErrFEFOAllLotsExpired,
			wantAllocCount: 0,
		},

		// ─── TC8: Истёкшая партия списывается при AllowExpired (scrap) ───
		{
			name: "expired_lot_allowed_for_scrap",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-EXP", 100, ptrTime(now.AddDate(0, 0, -5)), now.AddDate(0, 0, -30), domainInv.LotActive),
			},
			requestedQty:   40,
			nearExpiryDays: 7,
			allowExpired:   true,
			wantAllocated:  40,
			wantAllocCount: 1,
			wantWarnings:   1, // Warning о списании истёкшей
		},

		// ─── TC9: Карантинная партия пропускается ───
		{
			name: "quarantine_lot_skipped",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-Q", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -5), domainInv.LotQuarantine),
				mkLot(uuid.New(), "L-OK", 50, ptrTime(now.AddDate(0, 0, 60)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   40,
			nearExpiryDays: 7,
			wantAllocated:  40,
			wantAllocCount: 1, // Только из L-OK
			wantWarnings:   1, // Warning о пропущенной L-Q
		},

		// ─── TC10: Near-expiry warning ───
		{
			name: "near_expiry_warning_emitted",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-NEAR", 100, ptrTime(now.AddDate(0, 0, 3)), now.AddDate(0, 0, -5), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			allowNearExp:   true,
			wantAllocated:  50,
			wantAllocCount: 1,
			wantWarnings:   1, // near_expiry warning
		},

		// ─── TC11: Near-expiry партия пропускается если не разрешено ───
		{
			name: "near_expiry_skipped_when_not_allowed",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-NEAR", 100, ptrTime(now.AddDate(0, 0, 3)), now.AddDate(0, 0, -5), domainInv.LotActive),
				mkLot(uuid.New(), "L-OK", 50, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   40,
			nearExpiryDays: 7,
			allowNearExp:   false,
			wantAllocated:  40,
			wantAllocCount: 1, // Только из L-OK
			wantWarnings:   1, // near_expiry warning для L-NEAR
		},

		// ─── TC12: Партия без срока годности (упаковка) — идёт последней ───
		{
			name: "no_expiry_lot_goes_last",
			lots: []*domainInv.StockLot{
				// Без срока (NULLS LAST)
				mkLot(uuid.New(), "L-NOEXP", 100, nil, now.AddDate(0, 0, -5), domainInv.LotActive),
				// Со сроком — должен быть первым
				mkLot(uuid.New(), "L-EXP30", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 1, // Из L-EXP30 (имеет срок)
		},

		// ─── TC13: Равные сроки — FIFO по received_at ───
		{
			name: "equal_expiry_fifo_by_received",
			lots: []*domainInv.StockLot{
				// L-002 получен позже → второй при равных сроках
				mkLot(uuid.New(), "L-002", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -3), domainInv.LotActive),
				// L-001 получен раньше → первый при равных сроках
				mkLot(uuid.New(), "L-001", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -10), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 1, // Из L-001 (получен раньше)
		},

		// ─── TC14: WasSplit flag ───
		{
			name: "was_split_flag_set",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-001", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -5), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 1,
		},

		// ─── TC15: Пустой список партий ───
		{
			name:           "no_lots_available",
			lots:           []*domainInv.StockLot{},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantErr:        domainInv.ErrFEFOInsufficientStock,
			wantAllocCount: 0,
		},

		// ─── TC16: Множественное дробление — 3+ партии ───
		{
			name: "multi_split_three_lots",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-001", 20, ptrTime(now.AddDate(0, 0, 10)), now.AddDate(0, 0, -5), domainInv.LotActive),
				mkLot(uuid.New(), "L-002", 15, ptrTime(now.AddDate(0, 0, 20)), now.AddDate(0, 0, -4), domainInv.LotActive),
				mkLot(uuid.New(), "L-003", 30, ptrTime(now.AddDate(0, 0, 60)), now.AddDate(0, 0, -3), domainInv.LotActive),
			},
			requestedQty:   50,
			nearExpiryDays: 7,
			wantAllocated:  50,
			wantAllocCount: 3, // 20 + 15 + 15
		},

		// ─── TC17: Все партии заблокированы ───
		{
			name: "all_lots_blocked",
			lots: []*domainInv.StockLot{
				mkLot(uuid.New(), "L-B1", 100, ptrTime(now.AddDate(0, 0, 30)), now.AddDate(0, 0, -5), domainInv.LotBlocked),
				mkLot(uuid.New(), "L-B2", 50, ptrTime(now.AddDate(0, 0, 60)), now.AddDate(0, 0, -3), domainInv.LotBlocked),
			},
			requestedQty:   40,
			nearExpiryDays: 7,
			wantErr:        domainInv.ErrFEFOAllLotsBlocked,
			wantAllocCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := NewFEFOService(nil) // logger=nil для тестов

			req := domainInv.FEFORequest{
				ProductID:       productID,
				WarehouseID:     whID,
				Quantity:        tc.requestedQty,
				UOMID:           uomID,
				AllowNearExpiry: tc.allowNearExp,
				NearExpiryDays:  tc.nearExpiryDays,
				AllowExpired:    tc.allowExpired,
			}

			// Вызываем distributeFEFO напрямую (без БД)
			result, err := service.distributeFEFO(tc.lots, req, tc.nearExpiryDays)

			// Проверка ошибки
			if tc.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tc.wantErr)
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Проверка количества аллокаций
			if len(result.Allocations) != tc.wantAllocCount {
				t.Fatalf("allocations count: got %d, want %d",
					len(result.Allocations), tc.wantAllocCount)
			}

			// Проверка суммы
			allocated := totalAllocated(result)
			if allocated != tc.wantAllocated {
				t.Fatalf("total allocated: got %.3f, want %.3f",
					allocated, tc.wantAllocated)
			}

			// Проверка warnings
			if len(result.Warnings) < tc.wantWarnings {
				t.Fatalf("warnings count: got %d, want at least %d",
					len(result.Warnings), tc.wantWarnings)
			}
		})
	}
}

// ================================================================
// TestDistributeFEFO_Order — проверка правильности порядка партий
// ================================================================

func TestDistributeFEFO_Order(t *testing.T) {
	now := time.Now()
	productID := uuid.New()
	whID := uuid.New()
	uomID := uuid.New()

	// Партии в произвольном порядке — алгоритм должен отсортировать по FEFO
	lots := []*domainInv.StockLot{
		{
			ID: uuid.New(), LotNumber: "L-FAR", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: ptrTime(now.AddDate(0, 0, 90)),
			ReceivedAt: now.AddDate(0, 0, -1), Status: domainInv.LotActive,
		},
		{
			ID: uuid.New(), LotNumber: "L-NEAR", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: ptrTime(now.AddDate(0, 0, 5)),
			ReceivedAt: now.AddDate(0, 0, -10), Status: domainInv.LotActive,
		},
		{
			ID: uuid.New(), LotNumber: "L-MID", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: ptrTime(now.AddDate(0, 0, 30)),
			ReceivedAt: now.AddDate(0, 0, -5), Status: domainInv.LotActive,
		},
	}

	service := NewFEFOService(nil)

	req := domainInv.FEFORequest{
		ProductID: productID, WarehouseID: whID, Quantity: 50, UOMID: uomID,
		NearExpiryDays: 3, // L-NEAR (5 дней) не попадает в near-expiry
	}

	result, err := service.distributeFEFO(lots, req, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Allocations) != 1 {
		t.Fatalf("expected 1 allocation, got %d", len(result.Allocations))
	}

	// Должна быть выбрана L-NEAR (ближайший срок = 5 дней)
	if result.Allocations[0].LotNumber != "L-NEAR" {
		t.Fatalf("expected L-NEAR (nearest expiry), got %s",
			result.Allocations[0].LotNumber)
	}
}

// ================================================================
// TestDistributeFEFO_EqualExpiryFIFO — проверка FIFO при равных сроках
// ================================================================

func TestDistributeFEFO_EqualExpiryFIFO(t *testing.T) {
	now := time.Now()
	productID := uuid.New()
	whID := uuid.New()
	uomID := uuid.New()

	sameExpiry := ptrTime(now.AddDate(0, 0, 30))

	lots := []*domainInv.StockLot{
		{
			ID: uuid.New(), LotNumber: "L-LATE", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: sameExpiry,
			ReceivedAt: now.AddDate(0, 0, -1), // Получен позже
			Status: domainInv.LotActive,
		},
		{
			ID: uuid.New(), LotNumber: "L-EARLY", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: sameExpiry,
			ReceivedAt: now.AddDate(0, 0, -10), // Получен раньше
			Status: domainInv.LotActive,
		},
	}

	service := NewFEFOService(nil)

	req := domainInv.FEFORequest{
		ProductID: productID, WarehouseID: whID, Quantity: 50, UOMID: uomID,
	}

	result, err := service.distributeFEFO(lots, req, 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Allocations) != 1 {
		t.Fatalf("expected 1 allocation, got %d", len(result.Allocations))
	}

	// При равных сроках — FIFO: L-EARLY (получен раньше)
	if result.Allocations[0].LotNumber != "L-EARLY" {
		t.Fatalf("expected L-EARLY (FIFO), got %s", result.Allocations[0].LotNumber)
	}
}

// ================================================================
// TestDistributeFEFO_WasSplitFlag — проверка флага дробления
// ================================================================

func TestDistributeFEFO_WasSplitFlag(t *testing.T) {
	now := time.Now()
	productID := uuid.New()
	whID := uuid.New()
	uomID := uuid.New()

	lots := []*domainInv.StockLot{
		{
			ID: uuid.New(), LotNumber: "L-001", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: ptrTime(now.AddDate(0, 0, 30)),
			ReceivedAt: now, Status: domainInv.LotActive,
		},
	}

	service := NewFEFOService(nil)

	// TC1: Берём часть партии → WasSplit = true
	req1 := domainInv.FEFORequest{
		ProductID: productID, WarehouseID: whID, Quantity: 30, UOMID: uomID,
	}
	r1, _ := service.distributeFEFO(lots, req1, 7)
	if !r1.Allocations[0].WasSplit {
		t.Error("expected WasSplit=true for partial allocation")
	}

	// TC2: Берём всю партию → WasSplit = false
	req2 := domainInv.FEFORequest{
		ProductID: productID, WarehouseID: whID, Quantity: 100, UOMID: uomID,
	}
	r2, _ := service.distributeFEFO(lots, req2, 7)
	if r2.Allocations[0].WasSplit {
		t.Error("expected WasSplit=false for full allocation")
	}
}

// ================================================================
// TestDistributeFEFO_NoExpiryLots — партии без срока (упаковка)
// ================================================================

func TestDistributeFEFO_NoExpiryLots(t *testing.T) {
	now := time.Now()
	productID := uuid.New()
	whID := uuid.New()
	uomID := uuid.New()

	lots := []*domainInv.StockLot{
		// Все без срока — должны списываться по FIFO (received_at)
		{
			ID: uuid.New(), LotNumber: "L-LATE", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: nil,
			ReceivedAt: now.AddDate(0, 0, -1), Status: domainInv.LotActive,
		},
		{
			ID: uuid.New(), LotNumber: "L-EARLY", ProductID: productID, WarehouseID: whID, UOMID: uomID,
			QtyAvailable: 100, ExpiryDate: nil,
			ReceivedAt: now.AddDate(0, 0, -10), Status: domainInv.LotActive,
		},
	}

	service := NewFEFOService(nil)

	req := domainInv.FEFORequest{
		ProductID: productID, WarehouseID: whID, Quantity: 50, UOMID: uomID,
	}

	result, err := service.distributeFEFO(lots, req, 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Без срока → FIFO: L-EARLY (получен раньше)
	if result.Allocations[0].LotNumber != "L-EARLY" {
		t.Fatalf("expected L-EARLY (FIFO for no-expiry), got %s",
			result.Allocations[0].LotNumber)
	}
}

// ================================================================
// Хелперы
// ================================================================

func ptrTime(t time.Time) *time.Time {
	return &t
}

// testConverterWithRates — заглушка uom.Converter для table-driven тестов.
// rateMap: {(from, to): rate}. SameCategory возвращает false, если rate == 0.
func testConverterWithRates(t *testing.T, rateMap map[[2]uuid.UUID]float64) *domainUOM.Converter {
	t.Helper()
	// Если domainUOM.Converter — структура с map-полем:
	c := &domainUOM.Converter{
		Rates: rateMap,
	}
	return c
}

func lotFixture(productID, uomID uuid.UUID, qty float64, status domainInv.LotStatus, expiry time.Time) *domainInv.StockLot {
	return &domainInv.StockLot{
		ID:           uuid.New(),
		LotNumber:    "LOT-" + uomID.String()[:8],
		ProductID:    productID,
		WarehouseID:  uuid.New(),
		UOMID:        uomID,
		QtyAvailable: qty,
		Status:       status,
		ExpiryDate:   &expiry,
	}
}

// ─────────────────────────────────────────────────────────────
// Конверсионные тесты: запрос в ton, партия в kg (rate = 1000).
// Convert(1, ton, kg) = 1000 — одна тонна = 1000 кг.
// ─────────────────────────────────────────────────────────────

func TestDistributeFEFO_ConversionTonToKg_SingleLot(t *testing.T) {
	svc := NewFEFOService(slog.New(slog.DiscardHandler), nil)

	ton := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	kg := uuid.MustParse("00000000-0000-0000-0000-0000000000b1")
	productID := uuid.MustParse("00000000-0000-0000-0000-0000000000c1")

	conv := testConverterWithRates(t, map[[2]uuid.UUID]float64{
		{ton, kg}: 1000, // 1 ton = 1000 kg
	})

	lots := []*domainInv.StockLot{
		lotFixture(productID, kg, 5000, active, time.Now().AddDate(1, 0, 0)), // 5000 kg
	}
	req := domainInv.FEFORequest{
		ProductID:  productID,
		WarehouseID: uuid.New(),
		Quantity:   2,    // 2 ton (в единицах запроса)
		UOMID:      ton,
	}

	res, err := svc.distributeFEFO(lots, req, 7, conv)
	require.NoError(t, err)
	require.Len(t, res.Allocations, 1)
	// Аллокация в ЕДИНИЦАХ ПАРТИИ: 2 ton × 1000 = 2000 kg
	assert.Equal(t, 2000.0, res.Allocations[0].Quantity)
	assert.Equal(t, kg, res.Allocations[0].UOMID)
	assert.True(t, res.Allocations[0].WasSplit) // 2000 < 5000 — партия дробится
}

func TestDistributeFEFO_ConversionTonToKg_MultiLotSplit(t *testing.T) {
	svc := NewFEFOService(slog.New(slog.DiscardHandler), nil)

	ton := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	kg := uuid.MustParse("00000000-0000-0000-0000-0000000000b1")
	productID := uuid.MustParse("00000000-0000-0000-0000-0000000000c1")

	conv := testConverterWithRates(t, map[[2]uuid.UUID]float64{
		{ton, kg}: 1000,
	})

	lots := []*domainInv.StockLot{
		lotFixture(productID, kg, 1500, active, time.Now().AddDate(0, 0, 10)), // FEFO-первый
		lotFixture(productID, kg, 5000, active, time.Now().AddDate(0, 0, 20)),
	}
	req := domainInv.FEFORequest{
		ProductID:   productID,
		WarehouseID: uuid.New(),
		Quantity:    2, // 2 ton = 2000 kg
		UOMID:       ton,
	}

	res, err := svc.distributeFEFO(lots, req, 7, conv)
	require.NoError(t, err)
	require.Len(t, res.Allocations, 2)
	// Партия 1: 1500 kg = 1.5 ton → take=1.5, takeInLotUnits = 1500
	assert.Equal(t, 1500.0, res.Allocations[0].Quantity)
	assert.False(t, res.Allocations[0].WasSplit)
	// Партия 2: остаток 0.5 ton → 500 kg
	assert.Equal(t, 500.0, res.Allocations[1].Quantity)
	assert.True(t, res.Allocations[1].WasSplit)
}

func TestDistributeFEFO_ConversionIncompatibleCategories(t *testing.T) {
	svc := NewFEFOService(slog.New(slog.DiscardHandler), nil)

	ton := uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	liter := uuid.MustParse("00000000-0000-0000-0000-0000000000d1")
	productID := uuid.MustParse("00000000-0000-0000-0000-0000000000c1")

	conv := testConverterWithRates(t, map[[2]uuid.UUID]float64{
		{ton, liter}: 0, // SameCategory → false
	})

	lots := []*domainInv.StockLot{
		lotFixture(productID, liter, 5000, active, time.Now().AddDate(1, 0, 0)),
	}
	req := domainInv.FEFORequest{
		ProductID:   productID,
		WarehouseID: uuid.New(),
		Quantity:    1,
		UOMID:       ton,
	}

	_, err := svc.distributeFEFO(lots, req, 7, conv)
	require.Error(t, err)
	assert.ErrorIs(t, err, domainUOM.ErrIncompatibleCategories)
}