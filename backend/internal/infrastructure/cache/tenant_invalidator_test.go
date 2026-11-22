package cache

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"canning-erp/internal/domain/tenant"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type fakePool struct {
	invalidated atomic.Bool
}

func (p *fakePool) InvalidateTenant(id uuid.UUID) {
	p.invalidated.Store(true)
}

// Pub/sub: publish → eviction кэша + инвалидация пула на ПОДПИСАННОЙ реплике
func TestTenantInvalidation_PubSub(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	var loaderCalls int64
	tenantID := uuid.New()
	loader := func(ctx context.Context, sub string) (*tenant.Tenant, error) {
		atomic.AddInt64(&loaderCalls, 1)
		return &tenant.Tenant{ID: tenantID, Subdomain: sub, Status: tenant.StatusActive}, nil
	}
	cache, _ := NewTenantCache(loader, 10, time.Minute)

	pool := &fakePool{}
	inv := NewTenantInvalidator(rdb, cache, pool, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go inv.Run(ctx)

	// Prime cache
	cache.GetBySubdomain(ctx, "alpha")
	if cache.Len() != 1 {
		t.Fatal("cache must be primed")
	}

	// Publish (ретраи до успеха — переживает гонку подписки)
	msg := InvalidationMessage{TenantID: tenantID.String(), Subdomain: "alpha", Action: "suspend"}
	deadline := time.Now().Add(3 * time.Second)
	for cache.Len() > 0 && time.Now().Before(deadline) {
		_ = PublishTenantInvalidation(ctx, rdb, msg)
		time.Sleep(50 * time.Millisecond)
	}
	if cache.Len() != 0 {
		t.Fatal("cache entry must be evicted via pub/sub")
	}

	// Пул проинвалидирован
	if !pool.invalidated.Load() {
		t.Fatal("pool.InvalidateTenant must be called")
	}

	// Следующий get → loader снова
	cache.GetBySubdomain(ctx, "alpha")
	if atomic.LoadInt64(&loaderCalls) != 2 {
		t.Fatalf("loader calls: got %d, want 2 after invalidation", loaderCalls)
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}