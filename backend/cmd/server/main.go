package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"canning-erp/internal/config"
	"canning-erp/internal/interfaces/http"
	"canning-erp/internal/interfaces/http/handler"

	adminapp "canning-erp/internal/application/admin"
	authapp "canning-erp/internal/application/auth"
	bomapp "canning-erp/internal/application/bom"
	invapp "canning-erp/internal/application/inventory"
	mrpapp "canning-erp/internal/application/mrp"
	procapp "canning-erp/internal/application/procurement"
	prodapp "canning-erp/internal/application/production"
	reportapp "canning-erp/internal/application/report"
	tenantapp "canning-erp/internal/application/tenant"

	"canning-erp/internal/infrastructure/cache"
	"canning-erp/internal/infrastructure/database/postgres"
	"canning-erp/internal/infrastructure/ratelimit"
	"canning-erp/internal/infrastructure/realtime"
	"canning-erp/internal/infrastructure/security"
)

func main() {
	// ── 1. Конфиг ──
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// ── 2. Логгер ──
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// ── 3. Super Admin DB ──
	superAdminDB, err := postgres.NewSuperAdminDB(cfg.SuperAdminDSN)
	if err != nil {
		logger.Error("failed to connect super admin db", "error", err)
		os.Exit(1)
	}
	defer superAdminDB.Close()

	// ── 4. Security-адаптеры ──
	encryptor := security.NewAESGCMEncryptor(cfg.EncryptionKey)
	hasher := security.NewArgon2Hasher()
	jwtManager := security.NewJWTManager(cfg.JWTSecret, cfg.JWTSuperAdminSecret)

	// ── 5. Repos (super admin) ──
	tenantRepo := postgres.NewSuperAdminRepository(superAdminDB)
	saAuthRepo := postgres.NewSuperAdminAuthRepository(superAdminDB)

	// ── 6. Redis ──
	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
			DB:       cfg.RedisDB,
		})
		pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := rdb.Ping(pingCtx).Err()
		cancel()
		if err != nil {
			logger.Error("redis unavailable", "addr", cfg.RedisAddr, "error", err)
			if cfg.RateLimiterType == "redis" {
				os.Exit(1) // fail-fast: prod-конфиг требует Redis
			}
			rdb = nil // деградация на memory-limiter, single replica
		}
	}

	// ── 7. Rate limiter ──
	var rateLimiter ratelimit.RateLimiter
	switch cfg.RateLimiterType {
	case "redis":
		if rdb == nil {
			logger.Error("RATE_LIMITER_TYPE=redis but redis is not available", "error", err)
			os.Exit(1)
		}
		rateLimiter = ratelimit.NewRedis(rdb, cfg)
	default:
		rateLimiter = ratelimit.NewMemory(cfg)
	}

	// ── 8. Tenant connection pool ──
	pool := postgres.NewTenantConnectionPool(tenantRepo, encryptor, logger)
	defer pool.CloseAll()

	// ── 9. Tenant cache (LRU + TTL, loader из repo) ──
	tenantCache, err := cache.NewTenantCache(
		cache.RepoLoader(tenantRepo),
		cfg.TenantCacheSize,
		cfg.TenantCacheTTL,
	)
	if err != nil {
		logger.Error("tenant cache init", "error", err)
		os.Exit(1)
	}

	// ── 10. Pub/sub-инвалидатор кэша тенантов ──
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()
	if rdb != nil {
		invalidator := cache.NewTenantInvalidator(rdb, tenantCache, pool, logger)
		go func() {
			if err := invalidator.Run(appCtx); err != nil && err != context.Canceled {
				logger.Error("tenant invalidator stopped", "error", err)
			}
		}()
	}

	// ── 11. SSE ──
	sseHub := realtime.NewSSEHub(logger)
	ticketStore := realtime.NewInMemoryTicketStore(30 * time.Second)

	// ── 12. UoM-резолвер (общий для FEFO / Issue / Receive / MRP) ──
	uomResolver := postgres.NewUoMResolver()

	// ── 13. Репозитории модулей ──
	inventoryRepo := postgres.NewInventoryRepository()
	prodRepo := postgres.NewProductionLifecycleRepo()
	bomRepo := postgres.NewBOMRepository()
	mrpRepo := postgres.NewMRPRepository()
	procRepo := postgres.NewProcurementRepository()
	adminRepo := postgres.NewAdminRepository()
	traceRepo := postgres.NewTraceabilityRepository()
	idemStore := postgres.NewIdempotencyStore(cfg.IdempotencyStaleAfter)

	// ── 14. Use-cases ──

	// FEFO
	fefo := invapp.NewFEFOService(logger, uomResolver)
	receiveUC := invapp.NewReceiveUseCase(inventoryRepo, uomResolver, logger)
	issueUC := invapp.NewIssueUseCase(inventoryRepo, fefo, uomResolver, logger)
	countUC := invapp.NewCountUseCase(inventoryRepo, logger)
	linesUC := invapp.NewLinesUseCase(inventoryRepo, logger)

	// BOM: PlanOrderUseCase получает НАСТОЯЩИЙ BOMServiceAdapter (не nil)
	bomCreateUC := bomapp.NewCreateBOMUseCase(bomRepo, logger)
	bomVersionUC := bomapp.NewVersionUseCase(bomRepo, logger)
	bomLineUC := bomapp.NewLineUseCase(bomRepo, logger)
	bomApproveUC := bomapp.NewApproveUseCase(bomRepo, logger)
	bomQueryUC := bomapp.NewQueryUseCase(bomRepo, logger)
	bomService := bomapp.NewBOMServiceAdapter(bomQueryUC)

	// Production
	createOrderUC := prodapp.NewCreateOrderUseCase(prodRepo, logger)
	planOrderUC := prodapp.NewPlanOrderUseCase(prodRepo, bomService, fefo, logger)
	lifecycleUC := prodapp.NewOrderLifecycleUseCase(prodRepo, logger)

	// MRP
	exploder := mrpapp.NewBOMExploder(bomRepo)
	mrpSvc := mrpapp.NewMRPService(mrpRepo, exploder, uomResolver, logger)
	mrpApproveUC := mrpapp.NewApproveRecommendationUseCase(mrpRepo, procRepo, logger)

	// Procurement
	poCreateUC := procapp.NewCreatePOUseCase(procRepo, logger)
	poReceiveUC := procapp.NewReceiveUseCase(procRepo, inventoryRepo, uomResolver, logger)

	// Super Admin auth
	saAuthUC := tenantapp.NewSuperAdminAuthUseCase(saAuthRepo, hasher, jwtManager, logger)

	// Provision (Super Admin API)
	provisioner := postgres.NewDBProvisioner(
		superAdminDB, cfg.TenantMigrationsPath,
		cfg.DBHost, cfg.DBPort,
		cfg.MaintenanceUser, cfg.MaintenancePass,
	)
	provisionUC := &tenantapp.ProvisionUseCase{
		Repo:      tenantRepo,
		DBManager: provisioner,
		Encryptor: encryptor,
		Hasher:    hasher,
		Logger:    logger,
	}
	suspendUC := tenantapp.NewSuspendUseCase(tenantRepo, pool, logger)
	
	encryptor, err := security.NewAESGCMEncryptor(cfg.EncryptionKey)
    hasher := security.NewArgon2Hasher()
    provisionUC := &tenantapp.ProvisionUseCase{
		Repo: tenantRepo, DBManager: provisioner,
		Encryptor: encryptor, Hasher: hasher, Logger: logger,
	}
	usersUC := adminapp.NewUsersUseCase(adminRepo, hasher, logger)

	// Reports / Traceability / Admin users
	reportSvc := reportapp.NewReportService(logger)
	traceSvc := reportapp.NewTraceabilityService(traceRepo, logger)
	usersUC := adminapp.NewUsersUseCase(adminRepo, hasher, logger)

	// Auth (tenant)
	loginUC := authapp.NewLoginUseCase(logger)
	refreshUC := authapp.NewRefreshUseCase(logger)

	// ── 15. Handlers ──
	authHandler := handler.NewAuthHandler(loginUC, refreshUC, logger)
	meHandler := handler.NewMeHandler(logger)
	productHandler := handler.NewProductHandler(logger)
	inventoryHandler := handler.NewInventoryHandler(receiveUC, issueUC, countUC, linesUC, logger)
	productionHandler := handler.NewProductionHandler(createOrderUC, planOrderUC, lifecycleUC, logger)
	mrpHandler := handler.NewMRPHandler(mrpSvc, mrpApproveUC, logger)
	bomHandler := handler.NewBOMHandler(bomCreateUC, bomVersionUC, bomLineUC, bomApproveUC, bomQueryUC)
	adminHandler := handler.NewAdminHandler(usersUC, logger)
	reportHandler := handler.NewReportHandler(reportSvc, logger)
	traceabilityHandler := handler.NewTraceabilityHandler(traceSvc, logger)
	procurementHandler := handler.NewProcurementHandler(poCreateUC, poReceiveUC, logger)
	sseHandler := handler.NewSSEHandler(sseHub, ticketStore)
	saAuthHandler := handler.NewSuperAdminAuthHandler(saAuthUC, logger)
	tenantHandler := handler.NewTenantHandler(provisionUC, suspendUC, logger)
	healthHandler := handler.NewHealthHandler(superAdminDB, rdb, logger)

	// ── 16. HTTP-сервер ──
	deps := &http.ServerDeps{
		Config:              cfg,
		Logger:              logger,
		JWT:                 jwtManager,
		Hasher:              hasher,
		TenantCache:         tenantCache,
		Pool:                pool,
		RateLimiter:         rateLimiter,
		IdempotencyStore:    idemStore,
		SSEHub:              sseHub,
		TicketStore:         ticketStore,
		UoMResolver:         uomResolver,

		Auth:                authHandler,
		Me:                  meHandler,
		Product:             productHandler,
		Inventory:           inventoryHandler,
		Production:          productionHandler,
		MRP:                 mrpHandler,
		BOM:                 bomHandler,
		Admin:               adminHandler,
		Report:              reportHandler,
		Traceability:        traceabilityHandler,
		Procurement:         procurementHandler,
		SSE:                 sseHandler,
		SuperAdminAuth:      saAuthHandler,
		Tenant:              tenantHandler,
		Health:              healthHandler,
	}

	mux := http.NewServeMux()
	http.SetupRoutes(mux, deps)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		logger.Info("server starting", "port", cfg.Port, "rate_limiter", cfg.RateLimiterType)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	// Graceful shutdown: signal → Shutdown → pool.CloseAll → rdb.Close
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("server shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("forced shutdown", "error", err)
	}
	appCancel() // стоп goroutine-инвалидатора

	pool.CloseAll()
	if rdb != nil {
		_ = rdb.Close()
	}
	superAdminDB.Close()

	logger.Info("server stopped")
}