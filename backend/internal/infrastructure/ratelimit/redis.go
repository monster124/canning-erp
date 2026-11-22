package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// slidingWindowLua — атомарный sliding window:
//   1. ZREMRANGEBYSCORE — удалить хиты за пределами окна
//   2. ZCARD — счётчик активных хитов
//   3. ZADD + PEXPIRE — регистрация хита (member = UUID, уникален)
//
// Атомарность Lua критична: без неё два параллельных запроса
// прочитали бы одинаковый ZCARD и оба прошли лимит.
var slidingWindowLua = redis.NewScript(`
local key    = KEYS[1]
local now    = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit  = tonumber(ARGV[3])
local member = ARGV[4]

redis.call('ZREMRANGEBYSCORE', key, 0, now - window)
local count = redis.call('ZCARD', key)
if count < limit then
    redis.call('ZADD', key, now, member)
    redis.call('PEXPIRE', key, window + 1000)
    return 1
end
return 0
`)

type RedisRateLimiter struct {
	rdb *redis.Client
	cfg Config
}

func NewRedis(rdb *redis.Client, cfg Config) *RedisRateLimiter {
	return &RedisRateLimiter{rdb: rdb, cfg: cfg}
}

func (l *RedisRateLimiter) Allow(ctx context.Context, scope, identifier string) (bool, error) {
	c := l.cfg.For(scope)
	key := fmt.Sprintf("rl:%s:%s", scope, identifier)

	res, err := slidingWindowLua.Run(ctx, l.rdb,
		[]string{key},
		time.Now().UnixMilli(),
		c.Window.Milliseconds(),
		c.Max,
		uuid.NewString(), // уникальный member — ZADD не перезаписывает чужой хит
	).Int()
	if err != nil {
		return false, fmt.Errorf("redis rate limit: %w", err)
	}
	return res == 1, nil
}

// Close — no-op: клиент Redis принадлежит main (shared с pub/sub).
// Жизненный цикл управляется в cmd/server.
func (l *RedisRateLimiter) Close() error { return nil }