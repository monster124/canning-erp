package cache

import (
	"context"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/google/uuid"

	"canning-erp/internal/domain/tenant"
)

// TenantLoader — узкий загрузчик (легко мокается в тестах;
// адаптер RepoLoader оборачивает SuperAdminRepository).
type TenantLoader func(ctx context.Context, subdomain string) (*tenant.Tenant, error)

func RepoLoader(repo tenant.SuperAdminRepository) TenantLoader {
	return func(ctx context.Context, subdomain string) (*tenant.Tenant, error) {
		return repo.GetTenantBySubdomain(ctx, subdomain)
	}
}

type tenantEntry struct {
	t         *tenant.Tenant
	expiresAt time.Time
}

// TenantCache — LRU (size) + per-entry TTL.
// Потокобезопасен (hashicorp/golang-lru внутренне синхронизирован).
type TenantCache struct {
	lru    *lru.Cache[string, *tenantEntry]
	ttl    time.Duration
	loader TenantLoader
}

func NewTenantCache(loader TenantLoader, size int, ttl time.Duration) (*TenantCache, error) {
	if size <= 0 {
		size = 1000
	}
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	c, err := lru.New[string, *tenantEntry](size)
	if err != nil {
		return nil, err
	}
	return &TenantCache{lru: c, ttl: ttl, loader: loader}, nil
}

// GetBySubdomain — кэш-lookup → TTL-проверка → loader → fill.
func (c *TenantCache) GetBySubdomain(ctx context.Context, subdomain string) (*tenant.Tenant, error) {
	if e, ok := c.lru.Get(subdomain); ok {
		if time.Now().Before(e.expiresAt) {
			return e.t, nil
		}
		c.lru.Remove(subdomain) // TTL истёк
	}

	t, err := c.loader(ctx, subdomain)
	if err != nil {
		return nil, err
	}

	c.lru.Add(subdomain, &tenantEntry{t: t, expiresAt: time.Now().Add(c.ttl)})
	return t, nil
}

// Invalidate — eviction по поддомену
func (c *TenantCache) Invalidate(subdomain string) {
	c.lru.Remove(subdomain)
}

// InvalidateTenantID — eviction по ID (обход LRU-ключей;
// 1000 записей — дёшево)
func (c *TenantCache) InvalidateTenantID(id uuid.UUID) {
	for _, k := range c.lru.Keys() {
		if e, ok := c.lru.Get(k); ok && e.t.ID == id {
			c.lru.Remove(k)
		}
	}
}

func (c *TenantCache) Len() int { return c.lru.Len() }