package handler

import (
	"log/slog"
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/time/rate"

	"canning-erp/internal/config"
	"canning-erp/internal/interfaces/http/middleware"
)

// SetupRoutes — единственная точка регистрации всех маршрутов.
// Все зависимости приходят через ServerDeps (см. main.go).
func SetupRoutes(mux *http.ServeMux, deps *ServerDeps) {

	logger := deps.Logger
	cfg := deps.Config

	// ══════════════════════════════════════════════════════════
	// 1. ОБЪЯВЛЕНИЯ (до первого mux.Handle)
	// ══════════════════════════════════════════════════════════

	rateLimiter := deps.RateLimiter
	csrf := middleware.NewCSRFProtector()
	authMW := &middleware.AuthMiddleware{
		Hasher: deps.Hasher,
		JWT:    deps.JWT,
	}

	ticketStore := deps.TicketStore
	sseHub := deps.SSEHub
	idemStore := deps.IdempotencyStore
	idemRequired := middleware.Idempotency(idemStore, true) // required=true

	// ══════════════════════════════════════════════════════════
	// 2. ЦЕПОЧКИ MIDDLEWARE (объявлены до использования)
	// ══════════════════════════════════════════════════════════

	// Базовая цепочка для всех /api-роутов.
	baseChain := middleware.Chain(
		middleware.RequestID,                                  // ← ВСЕГДА первым
		middleware.Recover(logger),
		middleware.CORS(cfg.AllowedOrigins),
		rateLimiter.Middleware(),
	)

	// Публичные tenant-роуты: + tenant resolve (без auth).
	publicChain := middleware.Chain(
		middleware.RequestID,
		middleware.Recover(logger),
		middleware.CORS(cfg.AllowedOrigins),
		rateLimiter.Middleware(),
		middleware.TenantResolver(deps.TenantCache, deps.Pool), // ← кэш, НЕ repo
	)

	// Защищённые tenant-роуты: + JWT auth.
	protectedChain := middleware.Chain(
		middleware.RequestID,
		middleware.Recover(logger),
		middleware.CORS(cfg.AllowedOrigins),
		rateLimiter.Middleware(),
		middleware.TenantResolver(deps.TenantCache, deps.Pool),
		middleware.Auth(hasher, jwtManager),
	)

	// Super Admin auth (login/refresh/logout) — без tenant resolver.
	adminAuthChain := middleware.Chain(
		middleware.RequestID,
		middleware.Recover(logger),
		middleware.CORS(cfg.AllowedOrigins),
		rateLimiter.Middleware(),
	)

	// Защищённые Super Admin роуты (scope=superadmin).
	superAdminChain := middleware.Chain(
		middleware.RequestID,
		middleware.Recover(logger),
		middleware.CORS(cfg.AllowedOrigins),
		rateLimiter.Middleware(),
		middleware.SuperAdminAuth(deps.JWT),
	)

	// SSE-соединение: ticket-flow, НЕТ Bearer (EventSource без заголовков).
	sseChain := middleware.Chain(
		middleware.RequestID,
		middleware.Recover(logger),
		middleware.TicketAuth(ticketStore),
	)

	// ══════════════════════════════════════════════════════════
	// 3. ХЕНДЛЕРЫ (короткие алиасы)
	// ══════════════════════════════════════════════════════════

	authH := deps.Auth
	meH := deps.Me
	productH := deps.Product
	inventoryH := deps.Inventory
	productionH := deps.Production
	mrpH := deps.MRP
	bomH := deps.BOM
	adminH := deps.Admin
	reportH := deps.Report
	traceH := deps.Traceability
	procH := deps.Procurement
	sseH := deps.SSE
	saAuthH := deps.SuperAdminAuth
	tenantH := deps.Tenant
	healthH := deps.Health

	// ══════════════════════════════════════════════════════════
	// 4. HEALTH / METRICS (без auth)
	// ══════════════════════════════════════════════════════════

	mux.HandleFunc("GET /health", healthH.Liveness)
	mux.HandleFunc("GET /ready", healthH.Readiness)
	mux.Handle("GET /metrics", promhttp.Handler())

	// ══════════════════════════════════════════════════════════
	// 5. AUTH (tenant)
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/auth/login",
		publicChain(rateLimiter.LoginGuard()(http.HandlerFunc(authH.Login))))

	mux.Handle("POST /api/auth/refresh",
		publicChain(csrf.Verify(http.HandlerFunc(authH.Refresh))))

	mux.Handle("POST /api/auth/logout",
		publicChain(csrf.Verify(http.HandlerFunc(authH.Logout))))

	mux.Handle("GET /api/auth/me",
		protectedChain(http.HandlerFunc(meH.Me)))

	mux.Handle("POST /api/auth/change-password",
		protectedChain(csrf.Verify(http.HandlerFunc(meH.ChangePassword))))

	// ══════════════════════════════════════════════════════════
	// 6. SUPER ADMIN AUTH
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/admin/auth/login",
		adminAuthChain(rateLimiter.LoginGuard()(http.HandlerFunc(saAuthH.Login))))

	mux.Handle("POST /api/admin/auth/refresh",
		adminAuthChain(csrf.Verify(http.HandlerFunc(saAuthH.Refresh))))

	mux.Handle("POST /api/admin/auth/logout",
		adminAuthChain(csrf.Verify(http.HandlerFunc(saAuthH.Logout))))

	// ══════════════════════════════════════════════════════════
	// 7. SUPER ADMIN (tenants management)
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/admin/tenants",
		superAdminChain(http.HandlerFunc(tenantH.CreateTenant)))

	mux.Handle("GET /api/admin/tenants",
		superAdminChain(http.HandlerFunc(tenantH.ListTenants)))

	mux.Handle("POST /api/admin/tenants/{id}/suspend",
		superAdminChain(http.HandlerFunc(tenantH.SuspendTenant)))

	// ══════════════════════════════════════════════════════════
	// 8. SSE (ticket-flow)
	// ══════════════════════════════════════════════════════════

	// Выдача ticket — обычный Bearer auth.
	mux.Handle("POST /api/sse/ticket",
		protectedChain(http.HandlerFunc(sseH.IssueTicket)))

	// SSE-соединение — только ticket (EventSource не умеет заголовки).
	mux.Handle("GET /api/sse", sseChain(http.HandlerFunc(sseHub.ServeSSE)))

	// ══════════════════════════════════════════════════════════
	// 9. СКЛАД (каждая мутация: RBAC + idempotency рядом с хендлером)
	// ══════════════════════════════════════════════════════════

	// Receipts
	mux.Handle("POST /api/inventory/receipts",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.receive"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.CreateReceipt)))

	mux.Handle("POST /api/inventory/receipts/{id}/confirm",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.receive"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.ConfirmReceipt)))

	// Issues
	mux.Handle("POST /api/inventory/issues",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.issue"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.CreateIssue)))

	mux.Handle("POST /api/inventory/issues/{id}/confirm",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.issue"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.ConfirmIssue)))

	// Transfers
	mux.Handle("POST /api/inventory/transfers",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.transfer"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.CreateTransfer)))

	mux.Handle("POST /api/inventory/transfers/{id}/confirm",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.transfer"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.ConfirmTransfer)))

	// Counts
	mux.Handle("POST /api/inventory/counts",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.count"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.CreateCountSheet)))

	mux.Handle("POST /api/inventory/counts/{id}/confirm",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "inventory.adjust"),
			idemRequired,
		)(http.HandlerFunc(inventoryH.ConfirmCountSheet)))

	// ══════════════════════════════════════════════════════════
	// 10. ЧТЕНИЕ СКЛАДА
	// ═══════════════════════════-responsibility-═══════════════

	mux.Handle("GET /api/inventory/balances",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "inventory.read"))(
			http.HandlerFunc(inventoryH.GetBalances)))

	mux.Handle("GET /api/inventory/lots",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "inventory.read"))(
			http.HandlerFunc(inventoryH.GetLots)))

	// ══════════════════════════════════════════════════════════
	// 11. МАСТЕР-ДАННЫЕ (products)
	// ══════════════════════════════════════════════════════════

	mux.Handle("GET /api/products",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "inventory.read"))(
			http.HandlerFunc(productH.List)))

	mux.Handle("POST /api/products",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "masters.products.write"),
			idemRequired,
		)(http.HandlerFunc(productH.Create)))

	mux.Handle("GET /api/products/{id}",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "inventory.read"))(
			http.HandlerFunc(productH.Get)))

	// ══════════════════════════════════════════════════════════
	// 12. BOM
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/bom",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "bom.write"),
			idemRequired,
		)(http.HandlerFunc(bomH.Create)))

	mux.Handle("GET /api/bom",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "bom.read"))(
			http.HandlerFunc(bomH.List)))

	mux.Handle("POST /api/bom/{id}/versions",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "bom.write"),
			idemRequired,
		)(http.HandlerFunc(bomH.CreateVersion)))

	mux.Handle("POST /api/bom/{id}/lines",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "bom.write"),
			idemRequired,
		)(http.HandlerFunc(bomH.AddLine)))

	mux.Handle("POST /api/bom/{id}/approve",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "bom.approve"),
			idemRequired,
		)(http.HandlerFunc(bomH.Approve)))

	mux.Handle("GET /api/bom/{id}",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "bom.read"))(
			http.HandlerFunc(bomH.Get)))

	// ══════════════════════════════════════════════════════════
	// 13. PRODUCTION
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/production/orders",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.create"),
			idemRequired,
		)(http.HandlerFunc(productionH.CreateOrder)))

	mux.Handle("POST /api/production/orders/{id}/plan",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.execute"),
			idemRequired,
		)(http.HandlerFunc(productionH.PlanOrder)))

	mux.Handle("POST /api/production/orders/{id}/operations",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.execute"),
			idemRequired,
		)(http.HandlerFunc(productionH.AddOperation)))

	mux.Handle("POST /api/production/orders/{id}/start",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.execute"),
			idemRequired,
		)(http.HandlerFunc(productionH.StartOrder)))

	mux.Handle("POST /api/production/orders/{id}/complete",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.approve"),
			idemRequired,
		)(http.HandlerFunc(ethComplete)))

	mux.Handle("POST /api/production/orders/{id}/cancel",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.execute"),
			idemRequired,
		)(http.HandlerFunc(productionH.CancelOrder)))

	mux.Handle("POST /api/production/orders/{id}/quality",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "production.approve"),
			idemRequired,
		)(http.HandlerFunc(productionH.RecordQuality)))

	mux.Handle("GET /api/production/orders",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "production.read"))(
			http.HandlerFunc(productionH.ListOrders)))

	// ════════════════════════════════-responsibility-══════════
	// 14. MRP
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/mrp/run",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "mrp.run"),
			idemRequired,
		)(http.HandlerFunc(mrpH.Run)))

	mux.Handle("GET /api/mrp/runs",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "mrp.read"))(
			http.HandlerFunc(mrpH.ListRuns)))

	mux.Handle("GET /api/mrp/runs/{id}/recommendations",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "mrp.read"))(
			http.HandlerFunc(mrpH.ListRecommendations)))

	mux.Handle("POST /api/mrp/recommendations/{id}/approve",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "mrp.approve"),
			idemRequired,
		)(http.HandlerFunc(mrpH.ApproveRecommendation)))

	mux.Handle("POST /api/mrp/recommendations/{id}/reject",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "mrp.approve"),
			idemRequired,
		)(http.HandlerFunc(mrpH.RejectRecommendation)))

	// ══════════════════════════════════════════════════════════
	// 15. PROCUREMENT
	// ══════════════════════════════════════════════════════════

	mux.Handle("POST /api/procurement/purchase-orders",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "procurement.write"),
			idemRequired,
		)(http.HandlerFunc(procH.CreatePO)))

	mux.Handle("GET /api/procurement/purchase-orders",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "procurement.read"))(
			http.HandlerFunc(procH.ListPOs)))

	mux.Handle("GET /api/procurement/purchase-orders/{id}",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "procurement.read"))(
			http.HandlerFunc(procH.GetPO)))

	mux.Handle("POST /api/procurement/purchase-orders/{id}/send",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "procurement.approve"),
			idemRequired,
		)(http.HandlerFunc(procH.SendPO)))

	mux.Handle("POST /api/procurement/receive",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "procurement.receive"),
			idemRequired,
		)(http.HandlerFunc(procH.Receive)))

	// ══════════════════════════════════════════════════════════
	// 16. ADMIN (tenant users)
	// ══════════════════════════════════════════════════════════

	mux.Handle("GET /api/admin/users",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "admin.users.read"))(
			http.HandlerFunc(adminH.ListUsers)))

	mux.Handle("POST /api/admin/users",
		protectedChain(
			middleware.RequirePermission(deps.PermChecker, "admin.users.write"),
			idemRequired,
		)(http.HandlerFunc(adminH.CreateUser)))

	mux.Handle("GET /api/admin/audit",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "admin.audit.read"))(
			http.HandlerFunc(adminH.GetAuditLog)))

	// ══════════════════════════════════════════════════════════
	// 17. REPORTS / DASHBOARD / TRACEABILITY
	// ══════════════════════════════════════════════════════════

	mux.Handle("GET /api/reports/{type}",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "reports.read"))(
			http.HandlerFunc(reportH.GetReport)))

	mux.Handle("GET /api/reports/{type}/export",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "reports.export"))(
			http.HandlerFunc(reportH.Export)))

	mux.Handle("GET /api/dashboard",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "reports.read"))(
			http.HandlerFunc(reportH.Dashboard)))

	mux.Handle("GET /api/reports/traceability/{entityType}/{entityId}",
		protectedChain(middleware.RequirePermission(deps.PermChecker, "reports.read"))(
			http.HandlerFunc(traceH.Trace)))

	// ══════════════════════════════════════════════════════════
	// 18. 404 fallback
	// ══════════════════════════════════════════════════════════

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httperr := AppError{Error: "route not found"}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(httperr)
	})
}
