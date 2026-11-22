package middleware

import (
	"log/slog"
	"net/http"

	"canning-erp/internal/infrastructure/ratelimit"
)

// RateLimit — generic rate limiting для всех /api-роутов.
// Реализация лимитера (memory | redis) выбирается в main.go по
// RATE_LIMITER_TYPE и приходит сюда как интерфейс ratelimit.RateLimiter.
func RateLimit(rl ratelimit.RateLimiter, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := rateLimitKey(r)

			allowed, retryAfter, err := rl.Allow(r.Context(), key)
			if err != nil {
				// Лимитер недоступен (redis down) — fail-open с логом:
				// доступность API важнее защиты от брутфорса.
				// Fail-closed имеет смысл только для login-эндпоинтов.
				logger.Warn("rate limiter unavailable, fail-open",
					"error", err, "key", key)
				next.ServeHTTP(w, r)
				return
			}

			if !allowed {
				w.Header().Set("Retry-After", retryAfter)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"rate limit exceeded","code":"rate_limited"}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// LoginRateLimit — усиленный лимит для auth-эндпоинтов (login/refresh).
// Отдельный, более жёсткий бакет: защита от брутфорса паролей.
func LoginRateLimit(rl ratelimit.RateLimiter, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "login:" + rateLimitKey(r)

			allowed, retryAfter, err := rl.AllowLogin(r.Context(), key)
			if err != nil {
				// Для login — fail-closed: не отдаём брутфорсить пароли,
				// если лимитер лёг (особенно redis-режим).
				logger.Error("login rate limiter unavailable, fail-closed",
					"error", err, "key", key)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"rate limiter unavailable","code":"limiter_unavailable"}`))
				return
			}

			if !allowed {
				w.Header().Set("Retry-After", retryAfter)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"rate limit exceeded","code":"rate_limited"}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// rateLimitKey — ключ лимитера: IP (X-Forwarded-For → X-Real-IP → RemoteAddr).
func rateLimitKey(r *http.Request) string {
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}