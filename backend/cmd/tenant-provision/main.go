package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	tenantApp "canning-erp/internal/application/tenant"
	"canning-erp/internal/domain/tenant"
	"canning-erp/internal/infrastructure/database/postgres"
	"canning-erp/internal/infrastructure/security"
)

// CLI-обёртка над ProvisionUseCase (Prompt 1, с фиксами из раздела 0).
// Env: SUPER_ADMIN_DSN, ENCRYPTION_KEY, DB_HOST, DB_PORT,
//      DB_MAINT_USER, DB_MAINT_PASS, TENANT_MIGRATIONS_PATH
func main() {
	var (
		code         = flag.String("code", "", "Код тенанта [a-z0-9_], 5-63 символа (required)")
		legalName    = flag.String("legal-name", "", "Юридическое имя (required)")
		displayName  = flag.String("display-name", "", "Отображаемое имя (required)")
		subdomain    = flag.String("subdomain", "", "Поддомен (required)")
		contactEmail = flag.String("contact-email", "", "Контактный email (required)")
		adminEmail   = flag.String("admin-email", "", "Email первого админа (required)")
		adminPass    = flag.String("admin-password", "", "Пароль админа, ≥8 символов (required)")
		locale       = flag.String("locale", "ru", "Локаль: ru|en|bg")
		timezone     = flag.String("timezone", "Europe/Moscow", "Таймзона")
		phone        = flag.String("phone", "", "Телефон")
	)
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	req := tenant.ProvisionRequest{
		Code: *code, LegalName: *legalName, DisplayName: *displayName,
		Subdomain: *subdomain, ContactEmail: *contactEmail, ContactPhone: *phone,
		DefaultLocale: *locale, Timezone: *timezone,
		AdminEmail: *adminEmail, AdminPassword: *adminPass,
	}
	if err := req.Validate(); err != nil {
		logger.Error("invalid input", "error", err)
		os.Exit(1)
	}

	// ── Wiring (паритет с cmd/server) ──
	superDSN := os.Getenv("SUPER_ADMIN_DSN")
	if superDSN == "" {
		logger.Error("SUPER_ADMIN_DSN required")
		os.Exit(1)
	}
	encKey := os.Getenv("ENCRYPTION_KEY")
	if len(encKey) != 64 {
		logger.Error("ENCRYPTION_KEY must be 64 hex chars")
		os.Exit(1)
	}

	superAdminDB, err := postgres.NewSuperAdminDB(superDSN)
	if err != nil {
		logger.Error("super admin db", "error", err)
		os.Exit(1)
	}
	defer superAdminDB.Close()

	encryptor := security.NewAESGCMEncryptor(encKey)
	hasher := security.NewArgon2Hasher() // argon2id — НИКОГДА SHA256
	tenantRepo := postgres.NewSuperAdminRepository(superAdminDB)

	migPath := os.Getenv("TENANT_MIGRATIONS_PATH")
	if migPath == "" {
		migPath = "migrations/tenant"
	}
	provisioner := postgres.NewDBProvisioner(
		superAdminDB, migPath,
		envOr("DB_HOST", "localhost"), envInt("DB_PORT", 5432),
		os.Getenv("DB_MAINT_USER"), os.Getenv("DB_MAINT_PASS"),
	)

	uc := &tenantApp.ProvisionUseCase{
		Repo:      tenantRepo,
		DBManager: provisioner,
		Encryptor: encryptor,
		Hasher:    hasher,
		Logger:    logger,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	result, err := uc.Provision(ctx, req)
	if err != nil {
		logger.Error("provision failed", "code", *code, "error", err)
		os.Exit(1)
	}

	fmt.Printf(`✅ Тенант создан:
   ID:         %s
   Код:        %s
   БД:         erp_tenant_%s
   Статус:     %s
   Админ:      %s
`, result.ID, result.Code, result.Code, result.Status, *adminEmail)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	var v int
	if s := os.Getenv(k); s != "" {
		if _, err := fmt.Sscanf(s, "%d", &v); err == nil {
			return v
		}
	}
	return def
}