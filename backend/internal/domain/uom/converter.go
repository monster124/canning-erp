package uom

import (
	"errors"
	"math"
	"sync"

	"github.com/google/uuid"
)

// ================================================================
// UoM-конвертер
//
// Модель: каждая единица имеет factor_to_base относительно базовой
// единицы своей КАТЕГОРИИ (mass→kg, volume→l, count→pcs, length→m).
//
//   qty_in_target = qty * fromFactor / toFactor
//
// Кросс-категорийная конвертация (kg → l) физически бессмысленна
// без плотности — запрещена ErrIncompatibleCategories.
// ================================================================

var (
	ErrIncompatibleCategories = errors.New("cannot convert between units of different categories")
	ErrUnitNotFound           = errors.New("uom unit not found in cache")
	ErrNegativeQuantity       = errors.New("quantity must be non-negative")
)

// Unit — определение единицы (загружается из uom_units)
type Unit struct {
	ID         uuid.UUID
	CategoryID uuid.UUID
	Code       string
	Factor     float64 // factor_to_base
}

// Decimals — точность складского учёта: NUMERIC(18,3).
// ВСЕ результаты конвертации округляются до 3 знаков.
// Обоснование точности:
//   - БД-колонки qty NUMERIC(18,3) — округление ДО записи,
//     иначе БД округлит сама (truncate/round в зависимости от настроек)
//     и сумма аллокаций "поплывёт" относительно итога.
//   - Round-half-up (не banker's rounding): стандарт для складского
//     учёта, предсказуем для кладовщиков.
const Decimals = 3

// ================================================================
// Converter — потокобезопасный, с кэшем факторов
// ================================================================

type Converter struct {
	// Кэш: unitID → Unit. Загружается целиком (uom_units — мал,
	// десятки строк) и инвалидируется целиком при upsert.
	mu    sync.RWMutex
	units map[uuid.UUID]Unit
}

func NewConverter() *Converter {
	return &Converter{units: make(map[uuid.UUID]Unit)}
}

// Load — полная замена кэша (вызывается при старте и после upsert)
func (c *Converter) Load(units []Unit) {
	m := make(map[uuid.UUID]Unit, len(units))
	for _, u := range units {
		m[u.ID] = u
	}
	c.mu.Lock()
	c.units = m
	c.mu.Unlock()
}

// Invalidate — очистка кэша (последующая Load обязательна)
func (c *Converter) Invalidate() {
	c.mu.Lock()
	c.units = make(map[uuid.UUID]Unit)
	c.mu.Unlock()
}

// get — чтение из кэша под RLock
func (c *Converter) get(id uuid.UUID) (Unit, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	u, ok := c.units[id]
	return u, ok
}

// ================================================================
// Convert — основная операция
//
// qty_target = qty * from.Factor / to.Factor
//
// Гарантии:
//   - from.CategoryID == to.CategoryID, иначе ErrIncompatibleCategories
//   - qty >= 0, иначе ErrNegativeQuantity
//   - factor > 0 гарантирован CHECK-констрейнтом (миграция 0009) +
//     дополнительно проверяется в рантайме (защита от гонки кэша)
//   - результат округлён до Decimals (3) — см. комментарий выше
//   - идентичные единицы (from == to) → qty без изменений
//     (важно: без округления — иначе 100.0005 превратится в 100.001
//     при бессмысленной конвертации в себя)
// ================================================================

func (c *Converter) Convert(qty float64, from, to uuid.UUID) (float64, error) {
	if qty < 0 {
		return 0, ErrNegativeQuantity
	}

	// Идентичная единица — no-op
	if from == to {
		return qty, nil
	}

	fromU, ok := c.get(from)
	if !ok {
		return 0, ErrUnitNotFound
	}
	toU, ok := c.get(to)
	if !ok {
		return 0, ErrUnitNotFound
	}

	// ⚠️ Кросс-категория запрещена: kg → l требует плотности
	if fromU.CategoryID != toU.CategoryID {
		return 0, ErrIncompatibleCategories
	}

	// Рантайм-защита (констрейнт — в БД, но кэш мог быть загружен
	// до санитизации / из другой среды)
	if fromU.Factor <= 0 || toU.Factor <= 0 {
		return 0, errors.New("uom factor must be positive")
	}

	result := qty * fromU.Factor / toU.Factor

	return roundTo(result, Decimals), nil
}

// MustConvert — для мест, где совместимость гарантирована типами
// (один product.inventory_uom_id). Паника при ошибке программирования.
func (c *Converter) MustConvert(qty float64, from, to uuid.UUID) float64 {
	v, err := c.Convert(qty, from, to)
	if err != nil {
		panic("uom: MustConvert failed: " + err.Error())
	}
	return v
}

// SameCategory — проверка без конвертации (для валидации входных данных)
func (c *Converter) SameCategory(a, b uuid.UUID) (bool, error) {
	ua, ok := c.get(a)
	if !ok {
		return false, ErrUnitNotFound
	}
	ub, ok := c.get(b)
	if !ok {
		return false, ErrUnitNotFound
	}
	return ua.CategoryID == ub.CategoryID, nil
}

// roundTo — round-half-up до n знаков.
// math.RoundToEven (banker's) НЕ используется: для складского учёта
// нужна предсказуемость, а не статистическая несмещённость.
func roundTo(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}