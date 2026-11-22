package bom

import (
	"time"

	"github.com/google/uuid"
)

// ValidateLineInput — доменная валидация строки BOM (чистая, тестируемая)
func ValidateLineInput(headerProductID uuid.UUID, input LineInput) error {
	if input.ComponentProductID == uuid.Nil {
		return ErrComponentRequired
	}
	if input.Quantity <= 0 {
		return ErrInvalidQuantity
	}
	if input.ScrapFactor != 0 && (input.ScrapFactor < 1.0 || input.ScrapFactor > 10.0) {
		return ErrInvalidScrapFactor
	}
	if input.ComponentProductID == headerProductID {
		return ErrComponentIsSelf
	}
	return nil
}

// ValidateVersionPeriod — валидация SCD-периода
func ValidateVersionPeriod(from, to *time.Time) error {
	if from != nil && to != nil && !to.After(*from) {
		return ErrInvalidPeriod
	}
	return nil
}

// FindDuplicateLines — поиск дублей (component + operation) в списке строк.
// Возвращает ID первой строки-дубликата, если найден.
func FindDuplicateLines(lines []Line) (uuid.UUID, bool) {
	type key struct {
		component uuid.UUID
		operation string
	}
	seen := make(map[key]uuid.UUID, len(lines))

	for _, l := range lines {
		op := ""
		if l.OperationType != nil {
			op = *l.OperationType
		}
		k := key{component: l.ComponentProductID, operation: op}
		if prev, ok := seen[k]; ok {
			return prev, true
		}
		seen[k] = l.ID
	}
	return uuid.Nil, false
}

// ScrapOrDefault — 0 означает "не задано" → 1.0 (без потерь)
func ScrapOrDefault(scrap float64) float64 {
	if scrap == 0 {
		return 1.0
	}
	return scrap
}