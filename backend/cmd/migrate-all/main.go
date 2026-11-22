package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"canning-erp/internal/infrastructure/security"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
)

// ================================================================
// migrate-all — применяет миграции ко ВСЕМ активным тенантам.
//
//   --seed           → цепочка migrations/tenant-seed (demo-данные),
//                      schema_version НЕ обновляется
//   --tenant-code=X  → только тенант X
//   --dry-run        → показать текущие версии без применения
//
// CI (deploy): migrate-all → ненулевой exit при сбое → деплой стоп.
// ================================================================

func main() {
	var (
		superDSN   = flag.String("super-admin-dsn", os.Getenv("SUPER_ADMIN_DSN"), "Super Admin DB DSN")
		migPath    = flag.String("migrations-path", "migrations/tenant", "Путь к миграциям (schema-цепочка)")
		seed       = flag.Bool("seed", false, "Применить seed-цепочку (migrations/tenant-seed)")
		tenantCode = flag.String("tenant-code", "", "Только указанный тенант")
		dryRun     = flag.Bool("dry-run", false, "Показать версии без применения")
	)
	flag.Parse()

	if *superDSN == "" {
		fatal("SUPER_ADMIN_DSN required")
	}
	encKey := os.Getenv("ENCRYPTION_KEY")
	if encKey == "" {
		fatal("ENCRYPTION_KEY required")
	}
	if *seed {
		*migPath = "migrations/tenant-seed"
	}

	encryptor := security.NewAESGCMEncryptor(encKey)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	sa, err := sql.Open("postgres", *superDSN)
	if err != nil {
		fatal("open super admin: %v", err)
	}
	defer sa.Close()

	// Список тенантов (parameterized)
	rows, err := sa.QueryContext(ctx, `
		SELECT t.code, td.db_name, td.db_host, td.db_port, td.db_user, td.db_password_enc
		FROM tenant_databases td
		JOIN tenants t ON t.id = td.tenant_id
		WHERE t.status = 'active' AND ($1 = '' OR t.code = $1)
		ORDER BY t.code
	`, *tenantCode)
	if err != nil {
		fatal("list tenants: %v", err)
	}

	type tenant struct {
		code, dbName, host, user, passEnc string
		port                              int
	}
	var tenants []tenant
	for rows.Next() {
		var t tenant
		if err := rows.Scan(&t.code, &t.dbName, &t.host, &t.port, &t.user, &t.passEnc); err != nil {
			fatal("scan: %v", err)
		}
		tenants = append(tenants, t)
	}
	rows.Close()

	absPath, err := filepath.Abs(*migPath)
	if err != nil {
		fatal("abs path: %v", err)
	}
	sourceURL := "file://" + absPath

	migrated, uptodate, failed := 0, 0, 0
	for _, t := range tenants {
		pass, err := encryptor.Decrypt(t.passEnc)
		if err != nil {
			logger.Error("decrypt failed", "tenant", t.code, "error", err)
			failed++
			continue
		}
		dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
			t.user, url.QueryEscape(pass), t.host, t.port, t.dbName)

		if *dryRun {
			m, err := migrate.New(sourceURL, dsn)
			if err != nil {
				logger.Error("dry-run open", "tenant", t.code, "error", err)
				failed++
				continue
			}
			v, dirty, err := m.Version()
			m.Close()
			if errors.Is(err, migrate.ErrNilVersion) {
				logger.Info("dry-run", "tenant", t.code, "version", "none")
			} else if err != nil {
				logger.Error("dry-run version", "tenant", t.code, "error", err)
				failed++
			} else {
				logger.Info("dry-run", "tenant", t.code, "version", v, "dirty", dirty)
			}
			continue
		}

		m, err := migrate.New(sourceURL, dsn)
		if err != nil {
			logger.Error("migrate init", "tenant", t.code, "error", err)
			failed++
			continue
		}

		err = m.Up()
		version, _, _ := m.Version()
		m.Close()

		switch {
		case err == nil:
			migrated++
			logger.Info("migrated", "tenant", t.code, "to_version", version)
		case errors.Is(err, migrate.ErrNoChange):
			uptodate++
		default:
			failed++
			logger.Error("migration FAILED", "tenant", t.code, "error", err)
			continue // schema_version не обновляем при сбое
		}

		// schema_version — только для schema-цепочки
		if !*seed && version != nil {
			_, _ = sa.ExecContext(ctx, `
				UPDATE tenant_databases
				SET schema_version = $2, last_migrated_at = now()
				WHERE db_name = $1
			`, t.dbName, int(*version))
		}
	}

	logger.Info("migrate-all completed",
		"chain", *migPath, "tenants", len(tenants),
		"migrated", migrated, "up_to_date", uptodate, "failed", failed)

	if failed > 0 {
		os.Exit(1)
	}
}

func fatal(format string, args ...any) {
	slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error(fmt.Sprintf(format, args...))
	os.Exit(1)
}