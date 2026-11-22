package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	httperr "canning-erp/internal/interfaces/http"
	"canning-erp/internal/interfaces/http/middleware"
)

// TenantHandler — Super Admin API: создание / список / suspend тенантов.
type TenantHandler struct {
	// после успешного UpdateTenantStatus(suspended):

	// 1. Локальная инвалидация (эта реплика — мгновенно)
	h.tenantCache.Invalidate(t.Subdomain)
	h.pool.InvalidateTenant(id)

	// 2. Публикация для остальных реплик (K8s, 3 инстанса)
	if h.redis != nil {
		_ = cache.PublishTenantInvalidation(r.Context(), h.redis, cache.InvalidationMessage{
			TenantID:  id.String(),
			Subdomain: t.Subdomain,
			Action:    "suspend",
		})
	}
}