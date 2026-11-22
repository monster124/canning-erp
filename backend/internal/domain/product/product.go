package product

import (
	"time"

	"github.com/google/uuid"
)

type Type string
const (
	TypeRawMaterial  Type = "raw_material"
	TypeSemiFinished Type = "semi_finished"
	TypeFinishedGood Type = "finished_good"
	TypePackaging    Type = "packaging"
	TypeConsumable   Type = "consumable"
)

type Status string
const (
	StatusDraft        Status = "draft"
	StatusActive       Status = "active"
	StatusDiscontinued Status = "discontinued"
)

type TempClass string
const (
	TempAmbient     TempClass = "ambient"
	TempCool        TempClass = "cool"
	TempFrozen      TempClass = "frozen"
	TempControlled  TempClass = "controlled"
)

// Product — доменная сущность продукта
type Product struct {
	ID               uuid.UUID
	SKU              string
	Barcode          string
	Name             string
	Description      string
	CategoryID       *uuid.UUID
	Type             Type
	Status           Status
	BaseUOMID        uuid.UUID
	InventoryUOMID   uuid.UUID
	ProcurementUOMID *uuid.UUID
	ShelfLifeDays    *int
	StorageTempClass TempClass
	DefaultLocationID *uuid.UUID
	NetWeightKg      *float64
	GrossWeightKg    *float64
	VolumeL          *float64
	Attributes       map[string]any
	CreatedAt        time.Time
	UpdatedAt        time.Time
	CreatedBy        string
	UpdatedBy        string
}

// CreateRequest — DTO для создания продукта
type CreateRequest struct {
	SKU              string          `json:"sku"`
	Barcode          string          `json:"barcode"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	CategoryID       *uuid.UUID      `json:"category_id"`
	Type             Type            `json:"type"`
	BaseUOMID        uuid.UUID       `json:"base_uom_id"`
	InventoryUOMID   uuid.UUID       `json:"inventory_uom_id"`
	ProcurementUOMID *uuid.UUID      `json:"procurement_uom_id"`
	ShelfLifeDays    *int            `json:"shelf_life_days"`
	StorageTempClass TempClass       `json:"storage_temp_class"`
	DefaultLocationID *uuid.UUID     `json:"default_location_id"`
	NetWeightKg      *float64        `json:"net_weight_kg"`
	GrossWeightKg    *float64        `json:"gross_weight_kg"`
	VolumeL          *float64        `json:"volume_l"`
	Attributes       map[string]any  `json:"attributes"`
}

func (r *CreateRequest) Validate() error {
	if r.SKU == "" || len(r.SKU) > 50 {
		return ErrInvalidSKU
	}
	if r.Name == "" {
		return ErrEmptyName
	}
	if r.Type == "" {
		return ErrEmptyType
	}
	// Для готовой продукции обязателен срок годности (FEFO)
	if r.Type == TypeFinishedGood && (r.ShelfLifeDays == nil || *r.ShelfLifeDays <= 0) {
		return ErrShelfLifeRequired
	}
	return nil
}
