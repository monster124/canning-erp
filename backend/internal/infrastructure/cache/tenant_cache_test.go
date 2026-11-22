package cache

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"canning-erp/internal/domain/tenant"
	"github.com/google/uuid"
)

func mkLoader(calls *int64) TenantLoader {
	return func(ctx context.Context, sub string) (*tenant.Tenant, error) {
		atomic.AddInt64(calls, 1)
		return &tenant.Tenant{
			ID:        uuid.New(),
			Subdomain: sub,
			Status:    tenant.StatusActive,
		}, nil
	}
}

func TestTenantCache(t *testing.T) {
	t.Run("hit_avoids_loader", func(t *testing.T) {
		var calls int64
		c, _ := NewTenantCache(mkLoader(&calls), 10, time.Minute)

		c.GetBySubdomain(context.Background(), "alpha")
		c.GetBySubdomain(context.Background(), "alpha")
		c.GetBySubdomain(context.Background(), "alpha")

		if atomic.LoadInt64(&calls) != 1 {
			t.Fatalf("loader calls: got %d, want 1 (cache hit)", calls)
		}
	})

	t.Run("ttl_expiry_reloads", func(t *testing.T) {
		var calls int64
		c, _ := NewTenantCache(mkLoader(&calls), 10, 50*time.Millisecond)

		c.GetBySubdomain(context.Background(), "alpha")
		time.Sleep(80 * time.Millisecond)
		c.GetBySubdomain(context.Background(), "alpha")

		if atomic.LoadInt64(&calls) != 2 {
			t.Fatalf("loader calls after TTL: got %d, want 2", calls)
		}
	})

	t.Run("lru_eviction", func(t *testing.T) {
		var calls int64
		c, _ := NewTenantCache(mkLoader(&calls), 2, time.Minute)

		c.GetBySubdomain(context.Background(), "a") // 1
		c.GetBySubdomain(context.Background(), "b") // 2
		c.GetBySubdomain(context.Background(), "c") // evicts "a"

		if c.Len() != 2 {
			t.Fatalf("cache len: got %d, want 2", c.Len())
		}
		// "a" вытеснен → повторный get = loader
		c.GetBySubdomain(context.Background(), "a")
		if atomic.LoadInt64(&calls) != 4 {
			t.Fatalf("loader calls after LRU eviction: got %d, want 4", calls)
		}
	})

	t.Run("invalidate_subdomain", func(t *testing.T) {
		var calls int64
		c, _ := NewTenantCache(mkLoader(&calls), 10, time.Minute)

		c.GetBySubdomain(context.Background(), "alpha")
		c.Invalidate("alpha")
		c.GetBySubdomain(context.Background(), "alpha")

		if atomic.LoadInt64(&calls) != 2 {
			t.Fatalf("loader calls after invalidate: got %d, want 2", calls)
		}
	})

	t.Run("invalidate_tenant_id", func(t *testing.T) {
		id := uuid.New()
		loader := func(ctx context.Context, sub string) (*tenant.Tenant, error) {
			return &tenant.Tenant{ID: id, Subdomain: sub, Status: tenant.StatusActive}, nil
		}
		c, _ := NewTenantCache(loader, 10, time.Minute)

		c.GetBySubdomain(context.Background(), "alpha")
		c.GetBySubdomain(context.Background(), "beta") // тот же tenant ID

		c.InvalidateTenantID(id)
		if c.Len() != 0 {
			t.Fatalf("both entries must be evicted by tenant_id, len=%d", c.Len())
		}
	})
}