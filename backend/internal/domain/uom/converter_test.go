package uom

import (
	"math"
	"testing"

	"github.com/google/uuid"
)

// ================================================================
// Фикстуры: категории и единицы (факторы из seed 0001)
// ================================================================

var (
	catMass   = uuid.New()
	catVolume = uuid.New()
	catCount  = uuid.New()

	uKg   = Unit{ID: uuid.New(), CategoryID: catMass, Code: "kg", Factor: 1.0}
	uTon  = Unit{ID: uuid.New(), CategoryID: catMass, Code: "ton", Factor: 1000.0}
	uG    = Unit{ID: uuid.New(), CategoryID: catMass, Code: "g", Factor: 0.001}

	uL    = Unit{ID: uuid.New(), CategoryID: catVolume, Code: "l", Factor: 1.0}
	uMl   = Unit{ID: uuid.New(), CategoryID: catVolume, Code: "ml", Factor: 0.001}

	uPcs  = Unit{ID: uuid.New(), CategoryID: catCount, Code: "pcs", Factor: 1.0}
	uBox  = Unit{ID: uuid.New(), CategoryID: catCount, Code: "box", Factor: 12.0}
	uPallet = Unit{ID: uuid.New(), CategoryID: catCount, Code: "pallet", Factor: 960.0}
)

func newLoadedConverter() *Converter {
	c := NewConverter()
	c.Load([]Unit{uKg, uTon, uG, uL, uMl, uPcs, uBox, uPallet})
	return c
}

// ================================================================
// TestConvert — основной table-driven набор (kg↔ton, l↔ml, pcs↔box, kg→l)
// ================================================================

func TestConvert(t *testing.T) {
	conv := newLoadedConverter()

	tests := []struct {
		name    string
		qty     float64
		from    Unit
		to      Unit
		want    float64
		wantErr error
	}{
		// ── mass: kg ↔ ton ──
		{"kg_to_ton", 1500, uKg, uTon, 1.5, nil},
		{"ton_to_kg", 2.5, uTon, uKg, 2500, nil},
		{"kg_to_g", 0.5, uKg, uG, 500, nil},
		{"g_to_kg", 750, uG, uKg, 0.75, nil},
		{"ton_to_g", 0.001, uTon, uG, 1000, nil},

		// ── volume: l ↔ ml ──
		{"l_to_ml", 1.25, uL, uMl, 1250, nil},
		{"ml_to_l", 750, uMl, uL, 0.75, nil},

		// ── count: pcs ↔ box ──
		{"box_to_pcs", 10, uBox, uPcs, 120, nil},
		{"pcs_to_box", 24, uPcs, uBox, 2, nil},
		{"pallet_to_pcs", 1, uPallet, uPcs, 960, nil},
		{"pcs_to_pallet", 1920, uPcs, uPallet, 2, nil},

		// ── identity ──
		{"same_unit_noop", 123.456, uKg, uKg, 123.456, nil},

		// ── КРОСС-КАТЕГОРИЯ ЗАПРЕЩЕНА ──
		{"kg_to_l_cross_category", 1, uKg, uL, 0, ErrIncompatibleCategories},
		{"l_to_kg_cross_category", 1, uL, uKg, 0, ErrIncompatibleCategories},
		{"pcs_to_kg_cross_category", 12, uPcs, uKg, 0, ErrIncompatibleCategories},
		{"box_to_ml_cross_category", 1, uBox, uMl, 0, ErrIncompatibleCategories},

		// ── отрицательные количества ──
		{"negative_qty", -1, uKg, uTon, 0, ErrNegativeQuantity},

		// ── ноль валиден ──
		{"zero_qty", 0, uKg, uTon, 0, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := conv.Convert(tc.qty, tc.from.ID, tc.to.ID)

			if tc.wantErr != nil {
				if err != tc.wantErr {
					t.Fatalf("error: got %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("Convert(%v, %s→%s): got %v, want %v",
					tc.qty, tc.from.Code, tc.to.Code, got, tc.want)
			}
		})
	}
}

// ================================================================
// TestConvert_Rounding — потеря точности: округление до 3 знаков
// ================================================================

func TestConvert_Rounding(t *testing.T) {
	conv := newLoadedConverter()

	tests := []struct {
		name string
		qty  float64
		from Unit
		to   Unit
		want float64
	}{
		// 100 g → kg = 0.1 (точный)
		{"exact", 100, uG, uKg, 0.1},
		// 1 g → kg = 0.001 (точно на границе точности)
		{"boundary_exact", 1, uG, uKg, 0.001},
		// 0.0005 kg → g = 0.5 (точный в g, потеря в kg-домене)
		{"sub_precision", 0.0005, uKg, uG, 0.5},
		// 1/3 box → pcs = 4 (терминальная точность count-категории:
		// дробные штучные единицы запрещены бизнес-правилом
		// упаковки — округление ВВЕРХ — в ответственность вызывающего
		// кода, конвертер округляет half-up по общему правилу)
		{"third_of_box", 1.0 / 3.0, uBox, uPcs, 4},
		// Обратная конвертация после округления НЕ обязана быть identity:
		// 1/3 box → 4 pcs → 4/12 box = 0.333 (а не 0.3333...) —
		// документированная потеря ≤ 0.0005 на операцию
		{"roundtrip_precision_loss", 4, uPcs, uBox, 0.333},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := conv.Convert(tc.qty, tc.from.ID, tc.to.ID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// ================================================================
// TestConvert_UnknownUnits — cache miss
// ================================================================

func TestConvert_UnknownUnits(t *testing.T) {
	conv := newLoadedConverter()
	unknown := Unit{ID: uuid.New(), CategoryID: catMass, Code: "??", Factor: 1.0}

	if _, err := conv.Convert(1, unknown.ID, uKg.ID); err != ErrUnitNotFound {
		t.Fatalf("from-unknown: expected ErrUnitNotFound, got %v", err)
	}
	if _, err := conv.Convert(1, uKg.ID, unknown.ID); err != ErrUnitNotFound {
		t.Fatalf("to-unknown: expected ErrUnitNotFound, got %v", err)
	}
}

// ================================================================
// TestConverter_CacheLifecycle — Load / Invalidate / перезагрузка
// ================================================================

func TestConverter_CacheLifecycle(t *testing.T) {
	conv := NewConverter() // пустой

	// Пустой кэш → miss
	if _, err := conv.Convert(1, uKg.ID, uTon.ID); err != ErrUnitNotFound {
		t.Fatalf("empty cache: expected ErrUnitNotFound, got %v", err)
	}

	// Load → работает
	conv.Load([]Unit{uKg, uTon})
	if v, err := conv.Convert(1500, uKg.ID, uTon.ID); err != nil || v != 1.5 {
		t.Fatalf("after load: got %v, err=%v", v, err)
	}

	// Invalidate → снова miss
	conv.Invalidate()
	if _, err := conv.Convert(1, uKg.ID, uTon.ID); err != ErrUnitNotFound {
		t.Fatalf("after invalidate: expected ErrUnitNotFound, got %v", err)
	}

	// Перезагрузка с ИЗМЕНЁННЫМ фактором (upsert uom_units)
	updatedTon := uTon
	updatedTon.Factor = 2000 // тонна стала 2000 кг (гипотетический upsert)
	conv.Load([]Unit{uKg, updatedTon})
	if v, err := conv.Convert(2000, uKg.ID, uTon.ID); err != nil || v != 1.0 {
		t.Fatalf("after factor update: got %v, err=%v (stale cache?)", v, err)
	}
}

// ================================================================
// TestConverter_Concurrent — гонка Load/Convert (запускается с -race)
// ================================================================

func TestConverter_Concurrent(t *testing.T) {
	conv := newLoadedConverter()

	done := make(chan struct{})

	// Писатель: периодический reload
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			conv.Load([]Unit{uKg, uTon, uL, uMl, uPcs, uBox})
		}
	}()

	// Читатели: конвертации во время reload
	for i := 0; i < 4; i++ {
		go func() {
			for j := 0; j < 1000; j++ {
				_, _ = conv.Convert(1500, uKg.ID, uTon.ID)
				_, _ = conv.Convert(12, uPcs.ID, uBox.ID)
			}
		}()
	}

	<-done
	// Гонка детектируется флагом -race; здесь проверяем только
	// отсутствие паники/дедлока
}

// ================================================================
// TestMustConvert — контракт паники
// ================================================================

func TestMustConvert(t *testing.T) {
	conv := newLoadedConverter()

	if v := conv.MustConvert(1500, uKg.ID, uTon.ID); v != 1.5 {
		t.Fatalf("MustConvert: got %v", v)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("MustConvert with cross-category must panic")
		}
	}()
	conv.MustConvert(1, uKg.ID, uL.ID)
}

// ================================================================
// TestSameCategory
// ================================================================

func TestSameCategory(t *testing.T) {
	conv := newLoadedConverter()

	tests := []struct {
		name    string
		a, b    Unit
		want    bool
	}{
		{"mass_mass", uKg, uTon, true},
		{"mass_volume", uKg, uL, false},
		{"volume_volume", uMl, uL, true},
		{"count_count", uPcs, uPallet, true},
		{"count_mass", uBox, uKg, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := conv.SameCategory(tc.a.ID, tc.b.ID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// ================================================================
// TestConvert_RateIsUsedInFEFO — интеграционный контракт формулы rate
//
// FEFO использует rate = Convert(1, reqUOM, lotUOM).
// Проверяем формулу на конкретных числах: запрос в ton, партия в kg.
// ================================================================

func TestConvert_RateFEFOContract(t *testing.T) {
	conv := newLoadedConverter()

	// Запрос: 0.08 ton. Партия: 150 kg.
	// rate = Convert(1, ton, kg) = 1000 (кг в одной тонне)
	rate, err := conv.Convert(1, uTon.ID, uKg.ID)
	if err != nil || rate != 1000 {
		t.Fatalf("rate: got %v, err=%v", rate, err)
	}

	// Партия в единицах запроса: 150 kg / 1000 = 0.15 ton
	lotAvailInReq := 150.0 / rate
	if lotAvailInReq != 0.15 {
		t.Fatalf("lotAvailInReq: got %v, want 0.15", lotAvailInReq)
	}

	// Аллокация 0.08 ton → в единицах партии: 0.08 × 1000 = 80 kg
	takeInLotUnits := roundTo(0.08 * rate, Decimals)
	if takeInLotUnits != 80 {
		t.Fatalf("takeInLotUnits: got %v, want 80", takeInLotUnits)
	}
}