package ratelimit

import (
	"context"
	"time"
)

// RateLimiter — sliding window по ключу scope:identifier.
// Реализации: Memory (тесты/single-replica), Redis (prod, K8s multi-replica).
type RateLimiter interface {
	// Allow — true, если запрос в рамках лимита scope.
	// Ошибка инфраструктуры (Redis down) → err != nil;
	// вызывающий middleware решает политику (у нас — fail-open).
	Allow(ctx context.Context, scope, identifier string) (bool, error)
	Close() error
}

type LimiterConfig struct {
	Window time.Duration
	Max    int
}

type Config struct {
	Login   LimiterConfig // ключ: ip|email
	Default LimiterConfig // ключ: ip
}

func DefaultConfig() Config {
	return Config{
		Login:   LimiterConfig{Window: time.Minute, Max: 10},
		Default: LimiterConfig{Window: time.Minute, Max: 120},
	}
}

func (c Config) For(scope string) LimiterConfig {
	if scope == "login" {
		return c.Login
	}
	return c.Default
}