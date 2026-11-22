// internal/infrastructure/database/postgres/uom_resolver.go
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	"canning-erp/internal/domain/uom"
	"github.com/google/uuid"
)

// UoMResolverImpl — per-tenant кэши конвертеров + загрузка UoM продуктов.
// Кэши конвертеров привязаны к *sql.DB тенанта (identity по указателю).
type UoMResolverImpl struct {
	mu     sync.Mutex
	caches map[*sql.DB]*TenantUoMCache
}

func NewUoMResolver() *UoMResolverImpl {
	return &UoMResolverImpl{caches: make(map[*sql.DB]*TenantUoMCache)}
}

func (r *UoMResolverImpl) cacheFor(db *sql.DB) *TenantUoMCache {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.caches[db]; ok {
		return c
	}
	c := NewTenantUoMCache(db)
	r.caches[db] = c
	return c
}

func (r *UoMResolverImpl) Converter(ctx context.Context, db *sql.DB) (*uom.Converter, error) {
	return r.cacheFor(db).Get(ctx)
}

func (r *UoMResolverImpl) ProductUOMs(
	ctx context.Context, db *sql.DB, productID uuid.UUID,
) (*uom.ProductUOMs, error) {
	var p uom.ProductUOMs
	var procUOM sql.NullString

	err := db.QueryRowContext(ctx, `
		SELECT id, base_uom_id, inventory_uom_id, procurement_uom_id
		FROM products WHERE id = $1
	`, productID).Scan(&p.ProductID, &p.BaseUOMID, &p.InventoryUOMID, &procUOM)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("product %s not found", productID)
		}
		return nil, fmt.Errorf("get product uoms: %w", err)
	}
	if procUOM.Valid {
		id, _ := uuid.Parse(procUOM.String)
		p.ProcurementUOMID = &id
	}
	return &p, nil
}