package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestMemoryRateLimiter_SlidingWindow(t *testing.T) {
	cfg := Config{
		Login:   LimiterConfig{Window: 100 * time.Millisecond, Max: 2},
		Default: LimiterConfig{Window: time.Minute, Max: 100},
	}
	l := NewMemory(cfg)
	ctx := context.Background()

	// 2 из 2
	if ok, _ := l.Allow(ctx, "login", "ip|a@b.c"); !ok {
		t.Fatal("1st must be allowed")
	}
	if ok, _ := l.Allow(ctx, "login", "ip|a@b.c"); !ok {
		t.Fatal("2nd must be allowed")
	}
	// 3-й — отказ
	if ok, _ := l.Allow(ctx, "login", "ip|a@b.c"); ok {
		t.Fatal("3rd must be denied")
	}

	// Другой идентификатор — независим
	if ok, _ := l.Allow(ctx, "login", "ip|other@x.y"); !ok {
		t.Fatal("different identifier must be independent")
	}

	// Окно проскользнуло
	time.Sleep(150 * time.Millisecond)
	if ok, _ := l.Allow(ctx, "login", "ip|a@b.c"); !ok {
		t.Fatal("must be allowed after window slide")
	}
}