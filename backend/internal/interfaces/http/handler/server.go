package handler

import (
	"log/slog"
	"net/http"

	"canning-erp/internal/config"
	"canning-erp/internal/infrastructure/cache"
	"canning-erp/internal/infrastructure/database/postgres"
	"canning-erp/internal/infrastructure/ratelimit"
	"canning-erp/internal/infrastructure/realtime"
	"canning-erp/internal/infrastructure/security"
	"canning-erp/internal/interfaces/http/middleware"
)

// ServerDeps — единственный аргумент SetupRoutes. Собирается в cmd/server.
type ServerDeps struct {
	Config           *config.Config
	Logger           *slog.Logger
	JWT              *security.JWTManager
	Hasher           *security.Argon2Hasher
	TenantCache      *cache.TenantCache
	Pool             *postgres.TenantConnectionPool
	RateLimiter      ratelimit.RateLimiter
	IdempotencyStore *postgres.IdempotencyStore
	SSEHub           *realtime.SSEHub
	TicketStore      realtime.TicketStore // интерфейс или *InMemoryTicketStore — сверьте с realtime
	UoMResolver      *postgres.UoMResolver
	PermChecker      middleware.PermissionChecker

	Auth           *AuthHandler
	Me             *MeHandler
	Product        *ProductHandler
	Inventory      *InventoryHandler
	Production     *ProductionHandler
	MRP            *MRPHandler
	BOM            *BOMHandler
	Admin          *AdminHandler
	Report         *ReportHandler
	Traceability   *TraceabilityHandler
	Procurement    *ProcurementHandler
	SSE            *SSEHandler
	SuperAdminAuth *SuperAdminAuthHandler
	Tenant         *TenantHandler
	Health         *HealthHandler
}

// ListenAndServe — тонкая обёртка; timeouts задаёт cmd/server.
func ListenAndServe(addr string, h http.Handler) error {
	return http.ListenAndServe(addr, h)
}
