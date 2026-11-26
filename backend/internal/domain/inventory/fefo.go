package inventory

import (
	"time"

	"github.com/google/uuid"
)

// ================================================================
// FEFO Allocation — результат распределения количества по партиям
// ================================================================

// FEFOAllocation — одна порция списания из конкретной партии
type FEFOAllocation struct {
	ProductID uuid.UUID `json:"product_id"`
	LotID     uuid.UUID `json:"lot_id"`
	LotNumber string    `json:"lot_number"`
	Quantity  float64   `json:"quantity"`
	UOMID     uuid.UUID `json:"uom_id"`

	// Метаданные для алертов и аудита
	ExpiryDate  *time.Time `json:"expiry_date,omitempty"`
	WasSplit    bool       `json:"was_split"`     // true если партия была дроблена
	IsNearExpiry bool      `json:"is_near_expiry"` // true если срок < threshold
}

// FEFORequest — входные данные для аллокации
type FEFORequest struct {
	ProductID   uuid.UUID
	WarehouseID uuid.UUID
	Quantity    float64
	UOMID       uuid.UUID

	// Опционально: конкретная локация (для мобильного склада)
	LocationID *uuid.UUID

	// Опционально: конкретная партия (для списания по выбору кладовщика)
	LotID *uuid.UUID

	// Опции
	AllowNearExpiry bool    // Разрешить списание партий с приближающимся сроком
	NearExpiryDays   int     // Порог "приближающегося" срока (дней до expiry)
	AllowExpired     bool    // Разрешить списание истёкших (только для scrap-операций)
}

// FEFOResult — результат аллокации
type FEFOResult struct {
	Allocations   []FEFOAllocation
	TotalAllocated float64
	TotalAvailable float64
	Warnings      []FEFOWarning
}

// internal/domain/inventory/fefo.go (дополнение)

type FEFOPreviewResult struct {
	DocID    uuid.UUID     `json:"doc_id"`
	Previews []FEFOResult  `json:"previews"`
}

// FEFOWarning — некритичные предупреждения
type FEFOWarning struct {
	Type    string      `json:"type"`     // near_expiry, skipped_quarantine, skipped_expired, split
	LotID   uuid.UUID   `json:"lot_id"`
	LotNumber string    `json:"lot_number"`
	Message string      `json:"message"`
	ExpiryDate *time.Time `json:"expiry_date,omitempty"`
}

type FEFOBatchResult struct {
	Results        map[uuid.UUID]*FEFOResult
	TotalAllocated float64
	Warnings       []FEFOWarning
}
