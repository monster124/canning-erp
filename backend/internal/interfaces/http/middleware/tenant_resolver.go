package middleware

import (
	"context"
	"net/http"
	"strings"

	"canning-erp/internal/domain/tenant"
	"canning-erp/internal/infrastructure/database/postgres"
	"canning-erp/pkg/errors"
)

type ctxKey string

const (
	CtxKeyTenantID   ctxKey = "tenant_id"
	CtxKeyTenantCode ctxKey = "tenant_code"
	CtxKeyTenantDB   ctxKey = "tenant_db"
)

// TenantResolver — middleware определяет тенанта по поддомену
// и кладёт *sql.DB в контекст запроса
// internal/interfaces/http/middleware/tenant_resolver.go — ИЗМЕНЕНИЯ

// Было: func TenantResolver(repo tenant.SuperAdminRepository, pool *postgres.TenantConnectionPool)
// Стало:
func TenantResolver(tenantCache *cache.TenantCache, pool *postgres.TenantConnectionPool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			subdomain := extractSubdomain(r)
			if subdomain == "" {
				writeError(w, http.StatusBadRequest, "tenant subdomain not found")
				return
			}

			// ── Кэшированная резолвция (LRU + TTL 60с) ──
			t, err := tenantCache.GetBySubdomain(r.Context(), subdomain)
			if err != nil {
				if isNotFoundErr(err) {
					writeError(w, http.StatusNotFound, "tenant not found")
				} else {
					writeError(w, http.StatusInternalServerError, "failed to resolve tenant")
				}
				return
			}

			if t.Status != tenant.StatusActive {
				writeError(w, http.StatusForbidden, "tenant is not active")
				return
			}

			// ── Пул коннектов ──
			db, err := pool.GetDB(r.Context(), t.ID.String())
			if err != nil {
				// Возможные причины: тенант приостановлен между заполнением
				// кэша и получением коннекта; роль отозвана (ping → 42501);
				// протухший коннект. Инвалидация + ОДНА повторная резолвция
				// со свежим статусом из Super Admin DB.
				tenantCache.Invalidate(subdomain)

				t, err = tenantCache.GetBySubdomain(r.Context(), subdomain)
				if err != nil {
					writeError(w, http.StatusInternalServerError, "failed to resolve tenant")
					return
				}
				if t.Status != tenant.StatusActive {
					writeError(w, http.StatusForbidden, "tenant is not active")
					return
				}
				db, err = pool.GetDB(r.Context(), t.ID.String())
				if err != nil {
					writeError(w, http.StatusInternalServerError, "failed to connect to tenant database")
					return
				}
			}

			// ── Контекст (без изменений относительно Промта 1) ──
			ctx := r.Context()
			ctx = context.WithValue(ctx, CtxKeyTenantID, t.ID)
			ctx = context.WithValue(ctx, CtxKeyTenantCode, t.Code)
			ctx = context.WithValue(ctx, CtxKeyTenantDB, db)
			ctx = context.WithValue(ctx, "tenant_locale", t.DefaultLocale)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// extractSubdomain — извлекает поддомен из Host
// Пример: alpha.erp.app.com → "alpha"
func extractSubdomain(r *http.Request) string {
	host := r.Host
	// Удаляем порт
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		host = host[:idx]
	}

	parts := strings.Split(host, ".")
	if len(parts) < 3 {
		// Fallback: заголовок X-Tenant-Code (для API-клиентов без поддомена)
		if code := r.Header.Get("X-Tenant-Code"); code != "" {
			return code
		}
		return ""
	}

	return parts[0]
}

// GetTenantDB — хелпер для извлечения *sql.DB из контекста в handler'ах
func GetTenantDB(ctx context.Context) (*sql.DB, error) {
	db, ok := ctx.Value(CtxKeyTenantDB).(*sql.DB)
	if !ok || db == nil {
		return nil, errors.New("tenant db not found in context")
	}
	return db, nil
}

// GetTenantID — хелпер для извлечения ID тенанта из контекста
func GetTenantID(ctx context.Context) (uuid.UUID, error) {
	id, ok := ctx.Value(CtxKeyTenantID).(uuid.UUID)
	if !ok {
		return uuid.Nil, errors.New("tenant id not found in context")
	}
	return id, nil
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}