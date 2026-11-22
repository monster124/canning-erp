package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"

	"canning-erp/internal/infrastructure/security"
	_ "github.com/lib/pq"
)

// ================================================================
// seed-credentials — argon2id-пароли demo-пользователей из env.
//
// Seed-SQL вставляет users с password_hash='PENDING-SEED-CREDENTIALS'
// и status='pending' (SQL не умеет argon2id и env). Этот CLI
// активирует их. Вызывается из `make seed-tenant` / `make demo-env`.
//
// Env: SEED_ADMIN_PASSWORD, SEED_TECHNOLOGIST_PASSWORD,
//      SEED_STOREKEEPER_PASSWORD, SEED_PURCHASER_PASSWORD
// ================================================================

var demoUsers = []struct {
	Email  string
	EnvVar string
}{
	{"admin@demo.erp", "SEED_ADMIN_PASSWORD"},
	{"technologist@demo.erp", "SEED_TECHNOLOGIST_PASSWORD"},
	{"storekeeper@demo.erp", "SEED_STOREKEEPER_PASSWORD"},
	{"purchaser@demo.erp", "SEED_PURCHASER_PASSWORD"},
}

func main() {
	var (
		superDSN   = flag.String("super-admin-dsn", os.Getenv("SUPER_ADMIN_DSN"), "Super Admin DB DSN")
		tenantCode = flag.String("tenant-code", "demo", "Код тенанта")
	)
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	hasher := security.NewArgon2Hasher() // argon2id

	if *superDSN == "" {
		logger.Error("SUPER_ADMIN_DSN required")
		os.Exit(1)
	}
	encKey := os.Getenv("ENCRYPTION_KEY")
	if encKey == "" {
		logger.Error("ENCRYPTION_KEY required")
		os.Exit(1)
	}
	encryptor := security.NewAESGCMEncryptor(encKey)

	// 1. Поиск БД тенанта
	sa, err := sql.Open("postgres", *superDSN)
	if err != nil {
		logger.Error("open", "error", err)
		os.Exit(1)
	}
	defer sa.Close()

	var dbName, dbHost, dbUser, passEnc string
	var dbPort int
	err = sa.QueryRowContext(context.Background(), `
		SELECT td.db_name, td.db_host, td.db_port, td.db_user, td.db_password_enc
		FROM tenant_databases td
		JOIN tenants t ON t.id = td.tenant_id
		WHERE t.code = $1 AND t.status = 'active'
	`, *tenantCode).Scan(&dbName, &dbHost, &dbPort, &dbUser, &passEnc)
	if err != nil {
		logger.Error("tenant not found", "code", *tenantCode, "error", err)
		os.Exit(1)
	}

	pass, err := encryptor.Decrypt(passEnc)
	if err != nil {
		logger.Error("decrypt", "error", err)
		os.Exit(1)
	}

	db, err := sql.Open("postgres", fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=disable",
		dbUser, url.QueryEscape(pass), dbHost, dbPort, dbName))
	if err != nil {
		logger.Error("open tenant", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// 2. Пароли из env → argon2id → активация
	ctx := context.Background()
	set := 0
	for _, u := range demoUsers {
		password := os.Getenv(u.EnvVar)
		if password == "" {
			logger.Warn("env not set, skipping user", "env", u.EnvVar, "email", u.Email)
			continue
		}
		if len(password) < 8 {
			logger.Error("password too short (min 8)", "email", u.Email)
			os.Exit(1)
		}

		hash, err := hasher.Hash(password)
		if err != nil {
			logger.Error("hash", "email", u.Email, "error", err)
			os.Exit(1)
		}

		res, err := db.ExecContext(ctx, `
			UPDATE users
			SET password_hash = $2,
			    status = 'active',
			    must_change_password = false,
			    failed_login_count = 0,
			    locked_until = NULL,
			    updated_at = now(),
			    updated_by = 'seed-credentials'
			WHERE email = $1 AND password_hash = 'PENDING-SEED-CREDENTIALS'
		`, u.Email, hash)
		if err != nil {
			logger.Error("update", "email", u.Email, "error", err)
			os.Exit(1)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			set++
			logger.Info("credentials set", "email", u.Email)
		} else {
			logger.Warn("user not in pending state (already set?)", "email", u.Email)
		}
	}

	fmt.Printf("✅ Пароли установлены: %d/%d пользователей\n", set, len(demoUsers))
}