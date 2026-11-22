// internal/domain/uom/resolver.go
package uom

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
)

// Resolver — порт доступа к конвертеру конкретного тенанта
type Resolver interface {
	// Converter — готовый (прогретый) конвертер
	Converter(ctx context.Context, db *sql.DB) (*Converter, error)
	// ProductUOMs — единицы продукта (base/inventory/procurement)
	ProductUOMs(ctx context.Context, db *sql.DB, productID uuid.UUID) (*ProductUOMs, error)
}

type ProductUOMs struct {
	ProductID       uuid.UUID
	BaseUOMID       uuid.UUID
	InventoryUOMID  uuid.UUID
	ProcurementUOMID *uuid.UUID
}