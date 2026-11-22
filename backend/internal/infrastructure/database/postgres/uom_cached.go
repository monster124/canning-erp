// internal/infrastructure/database/postgres/uom_cached.go

package postgres

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"canning-erp/internal/domain/uom"
)

// TenantUoMCache — per-tenant кэш конвертера с ленивой загрузкой.
// Ключ: tenant DB (каждая tenant-БД имеет свой набор uom_units,
// UUID единиц НЕ совпадают между тенантами — обязателен per-tenant кэш).
type TenantUoMCache struct {
	mu        sync.Mutex
	conv      *uom.Converter
	loadedAt  time.Time
	ttl       time.Duration
	db        *sql.DB
}

func NewTenantUoMCache(db *sql.DB) *TenantUoMCache {
	return &TenantUoMCache{
		conv: uom.NewConverter(),
		db:   db,
		ttl:  5 * time.Minute, // uom меняются редко; upsert — через Invalidate
	}
}

// Get — конвертер; ленивая загрузка при первом обращении / после TTL
func (c *TenantUoMCache) Get(ctx context.Context) (*uom.Converter, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.loadedAt.IsZero() || time.Since(c.loadedAt) > c.ttl {
		units, err := NewUoMLoader().LoadAll(ctx, c.db)
		if err != nil {
			return nil, err
		}
		c.conv.Load(units)
		c.loadedAt = time.Now()
	}
	return c.conv, nil
}

// Invalidate — вызывается после upsert uom_units
func (c *TenantUoMCache) Invalidate() {
	c.mu.Lock()
	c.loadedAt = time.Time{}
	c.mu.Unlock()
}