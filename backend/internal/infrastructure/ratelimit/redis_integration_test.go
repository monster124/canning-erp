//go:build integration

package ratelimit

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	redismod "github.com/testcontainers/testcontainers-go/modules/redis"
)

func TestRedisRateLimiter_SlidingWindow(t *testing.T) {
	ctx := context.Background()

	container, err := redismod.RunContainer(ctx,
		testcontainers.WithImage("redis:7-alpine"),
	)
	if err != nil {
		t.Fatalf("start redis: %v", err)
	}
	defer container.Terminate(ctx)

	connStr, _ := container.ConnectionString(ctx)
	opts, _ := redis.ParseURL(connStr)
	rdb := redis.NewClient(opts)
	defer rdb.Close()

	l := NewRedis(rdb, Config{
		Login:   LimiterConfig{Window: 500 * time.Millisecond, Max: 3},
		Default: LimiterConfig{Window: time.Minute, Max: 100},
	})

	// 3 из 3
	for i := 0; i < 3; i++ {
		ok, err := l.Allow(ctx, "login", "ip|test@x.y")
		if err != nil || !ok {
			t.Fatalf("attempt %d: ok=%v err=%v", i+1, ok, err)
		}
	}
	// 4-й — отказ (атомарность Lua: параллельные тоже не пройдут)
	if ok, _ := l.Allow(ctx, "login", "ip|test@x.y"); ok {
		t.Fatal("4th must be denied")
	}

	// Sliding: окно прошло
	time.Sleep(600 * time.Millisecond)
	if ok, err := l.Allow(ctx, "login", "ip|test@x.y"); err != nil || !ok {
		t.Fatalf("after window: ok=%v err=%v", ok, err)
	}
}

// Атомарность под параллелизмом: 20 горутин, лимит 5 → ровно 5 allowed
func TestRedisRateLimiter_ConcurrentAtomicity(t *testing.T) {
	ctx := context.Background()

	container, _ := redismod.RunContainer(ctx, testcontainers.WithImage("redis:7-alpine"))
	defer container.Terminate(ctx)

	connStr, _ := container.ConnectionString(ctx)
	opts, _ := redis.ParseURL(connStr)
	rdb := redis.NewClient(opts)
	defer rdb.Close()

	l := NewRedis(rdb, Config{
		Login:   LimiterConfig{Window: 10 * time.Second, Max: 5},
		Default: LimiterConfig{Window: time.Minute, Max: 100},
	})

	var allowed int64
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := l.Allow(ctx, "login", "ip|race@x.y")
			if err == nil && ok {
				atomic.AddInt64(&allowed, 1)
			}
		}()
	}
	wg.Wait()

	if allowed != 5 {
		t.Fatalf("concurrent allows: got %d, want exactly 5 (Lua atomicity violated)", allowed)
	}
}