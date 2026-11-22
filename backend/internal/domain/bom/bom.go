package bom

import (
	"time"

	"github.com/google/uuid"
)

// ================================================================
// Value Objects
// ================================================================

type VersionStatus string

const (
	StatusDraft    VersionStatus = "draft"
	StatusApproved VersionStatus = "approved"
	StatusArchived VersionStatus = "archived"
)

// ================================================================
// Entities
// ================================================================

type Header struct {
	ID        uuid.UUID
	ProductID uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy string
	UpdatedBy string
}

type Version struct {
	ID         uuid.UUID
	HeaderID   uuid.UUID
	VersionNo  int
	Status     VersionStatus
	ValidFrom  *time.Time
	ValidTo    *time.Time
	ApprovedAt *time.Time
	ApprovedBy string
	Notes      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	CreatedBy  string
	UpdatedBy  string
}

type Line struct {
	ID                 uuid.UUID
	VersionID          uuid.UUID
	ComponentProductID uuid.UUID
	Quantity           float64
	UOMID              uuid.UUID
	ScrapFactor        float64
	OperationType      *string // NULL = не привязан к этапу
	Notes              string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CreatedBy          string
	UpdatedBy          string
}

// LineWithProduct — строка с данными компонента (для UI и snapshot)
type LineWithProduct struct {
	Line
	ProductSKU  string
	ProductName string
	ProductType string
	UOMSymbol   string
}

// ProductInfo — данные продукта для валидации
type ProductInfo struct {
	ID     uuid.UUID
	Type   string // product_type::text
	Status string // product_status::text
}

// ================================================================
// Snapshot — JSONB-снимок для production_orders.bom_snapshot
//
// ⚠️ КОНТРАКТ: структура обязана быть совместима с
// production.getComponentsForOperation (Prompt 7), который парсит:
//   bomSnapshot["lines"] → []any
//   line["product_id"].(string)
//   line["quantity"].(float64)
//   line["uom_id"].(string)
//   line["scrap_factor"].(float64)
//   line["operation_type"].(string)  ← БЕЗ ok-check: ключ обязан присутствовать!
//
// Поэтому в SnapshotLine ЗАПРЕЩЁН omitempty — все ключи сериализуются всегда.
// Контракт зафиксирован тестом TestSnapshotJSONCompatibility.
// ================================================================

type Snapshot struct {
	VersionID  string         `json:"version_id"`
	VersionNo  int            `json:"version_no"`
	ApprovedAt string         `json:"approved_at"`
	ProductID  string         `json:"product_id"`
	Lines      []SnapshotLine `json:"lines"`
}

type SnapshotLine struct {
	ProductID     string  `json:"product_id"`
	ProductSKU    string  `json:"product_sku"`
	ProductName   string  `json:"product_name"`
	Quantity      float64 `json:"quantity"`
	UOMID         string  `json:"uom_id"`
	ScrapFactor   float64 `json:"scrap_factor"`
	OperationType string  `json:"operation_type"`
}

// ================================================================
// DTOs
// ================================================================

type CreateBOMInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Notes     string    `json:"notes"`
}

type CreateVersionInput struct {
	HeaderID          uuid.UUID  `json:"header_id"`
	CopyFromVersionID *uuid.UUID `json:"copy_from_version_id"` // Клонировать строки из версии
	Notes             string     `json:"notes"`
}

type LineInput struct {
	ComponentProductID uuid.UUID `json:"component_product_id"`
	Quantity           float64   `json:"quantity"`
	UOMID              uuid.UUID `json:"uom_id"`
	ScrapFactor        float64   `json:"scrap_factor"` // 0 → default 1.0
	OperationType      *string   `json:"operation_type"`
	Notes              string    `json:"notes"`
}

type CreateBOMResult struct {
	Header  *Header  `json:"header"`
	Version *Version `json:"version"`
}