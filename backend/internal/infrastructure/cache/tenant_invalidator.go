package cache

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const TenantInvalidationChannel = "tenant:invalidate"

type InvalidationMessage struct {
	TenantID  string `json:"tenant_id"`
	Subdomain string `json:"subdomain"`
	Action    string `json:"action"` // suspend | terminate | provision | reactivate
}

// PoolInvalidator — узкий интерфейс (pool из postgres; избегаем
// жёсткой зависимости для тестируемости)
type PoolInvalidator interface {
	InvalidateTenant(tenantID uuid.UUID)
}

type TenantInvalidator struct {
	rdb    *redis.Client
	cache  *TenantCache
	pool   PoolInvalidator
	logger *slog.Logger
}

func NewTenantInvalidator(rdb *redis.Client, c *TenantCache, pool PoolInvalidator, logger *slog.Logger) *TenantInvalidator {
	return &TenantInvalidator{rdb: rdb, cache: c, pool: pool, logger: logger}
}

// Run — подписчик; блокируется до ctx.Done(). Запускать в goroutine
// с app-lifecycle контекстом (graceful shutdown).
func (inv *TenantInvalidator) Run(ctx context.Context) error {
	sub := inv.rdb.Subscribe(ctx, TenantInvalidationChannel)
	defer sub.Close()

	ch := sub.Channel()
	inv.logger.Info("tenant invalidation subscriber started",
		"channel", TenantInvalidationChannel)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-ch:
			if !ok {
				return nil
			}
			var m InvalidationMessage
			if err := json.Unmarshal([]byte(msg.Payload), &m); err != nil {
				inv.logger.Warn("bad invalidation message", "error", err)
				continue
			}
			inv.apply(m)
		}
	}
}

func (inv *TenantInvalidator) apply(m InvalidationMessage) {
	if m.Subdomain != "" {
		inv.cache.Invalidate(m.Subdomain)
	}
	if id, err := uuid.Parse(m.TenantID); err == nil {
		inv.cache.InvalidateTenantID(id)
		inv.pool.InvalidateTenant(id) // закрыть коннекты к БД тенанта
	}
	inv.logger.Info("tenant cache invalidated",
		"tenant_id", m.TenantID, "subdomain", m.Subdomain, "action", m.Action)
}

// PublishTenantInvalidation — вызывается Super Admin-операциями
// (suspend/terminate/provision) на ЛЮБОЙ реплике.
func PublishTenantInvalidation(ctx context.Context, rdb *redis.Client, m InvalidationMessage) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return rdb.Publish(ctx, TenantInvalidationChannel, data).Err()
}

// WaitForPropagation — хелпер для тестов: ждёт eviction до deadline.
func WaitForPropagation(cache *TenantCache, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for cache.Len() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return cache.Len() == 0
}