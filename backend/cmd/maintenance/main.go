package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"canning-erp/internal/infrastructure/security"
	_ "github.com/lib/pq"
)

// ================================================================
// maintenance — runner планового обслуживания (K8s CronJob / make).
//
// Итерирует активных тенантов из Super Admin DB и выполняет
// идемпотентные задачи:
//   expire_lots        — блокировка истёкших партий (fn_expire_lots)
//   refresh_stats      — REFRESH mv_daily_production_stats
//   idempotency_sweep  — очистка idempotency_keys старше 24ч
//
// Каждый запуск пишется в maintenance_log тенанта.
// Выход: 0 — все ок; 1 — были сбои (K8s пометит job failed → алерт).
// ================================================================

type tenantTarget struct {
	Code    string
	DBName  string
	Host    string
	Port    int
	User    string
	PassEnc string
}

var validJobs = map[string]bool{
	"expire_lots":       true,
	"refresh_stats":     true,
	"idempotency_sweep": true,
}

func main() {
	var (
		superDSN   = flag.String("super-admin-dsn", os.Getenv("SUPER_ADMIN_DSN"), "Super Admin DB DSN")
		jobsFlag   = flag.String("jobs", "expire_lots,refresh_stats,idempotency_sweep", "Список задач через запятую")
		tenantCode = flag.String("tenant-code", "", "Только указанный тенант")
		timeout    = flag.Duration("timeout", 5*time.Minute, "Общий таймаут")
	)
	flag.Parse()

	if *superDSN == "" {
		logFatal("SUPER_ADMIN_DSN required")
	}
	encKey := os.Getenv("ENCRYPTION_KEY")
	if encKey == "" {
		logFatal("ENCRYPTION_KEY required")
	}
	encryptor := security.NewAESGCMEncryptor(encKey)

	jobs := strings.Split(*jobsFlag, ",")
	for _, j := range jobs {
		if !validJobs[strings.TrimSpace(j)] {
			logFatal("unknown job: %s (valid: expire_lots, refresh_stats, idempotency_sweep)", j)
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	// 1. Список тенантов (parameterized — $1 = '' → все)
	sa, err := sql.Open("postgres", *superDSN)
	if err != nil {
		logFatal("open super admin: %v", err)
	}
	defer sa.Close()

	rows, err := sa.QueryContext(ctx, `
		SELECT t.code, td.db_name, td.db_host, td.db_port, td.db_user, td.db_password_enc
		FROM tenant_databases td
		JOIN tenants t ON t.id = td.tenant_id
		WHERE t.status = 'active' AND ($1 = '' OR t.code = $1)
		ORDER BY t.code
	`, *tenantCode)
	if err != nil {
		logFatal("list tenants: %v", err)
	}

	var tenants []tenantTarget
	for rows.Next() {
		var t tenantTarget
		if err := rows.Scan(&t.Code, &t.DBName, &t.Host, &t.Port, &t.User, &t.PassEnc); err != nil {
			logFatal("scan tenant: %v", err)
		}
		tenants = append(tenants, t)
	}
	rows.Close()

	if len(tenants) == 0 {
		logger.Warn("no active tenants found")
		return
	}

	// 2. Выполнение по тенантам
	failures := 0
	for _, t := range tenants {
		pass, err := encryptor.Decrypt(t.PassEnc)
		if err != nil {
			logger.Error("decrypt password failed", "tenant", t.Code, "error", err)
			failures++
			continue
		}
		dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
			t.User, url.QueryEscape(pass), t.Host, t.Port, t.DBName)

		db, err := sql.Open("postgres", dsn)
		if err != nil {
			logger.Error("open tenant db", "tenant", t.Code, "error", err)
			failures++
			continue
		}

		tenantFailed := false
		for _, job := range jobs {
			if err := runJob(ctx, db, job); err != nil {
				logger.Error("job failed", "tenant", t.Code, "job", job, "error", err)
				tenantFailed = true
			}
		}
		if tenantFailed {
			failures++
		}
		db.Close()
	}

	logger.Info("maintenance completed",
		"tenants", len(tenants), "jobs", jobs, "failures", failures)

	if failures > 0 {
		os.Exit(1)
	}
}

// runJob — одна задача + запись в maintenance_log
func runJob(ctx context.Context, db *sql.DB, job string) error {
	start := time.Now()
	var rowsAffected int64
	var err error

	switch job {
	case "expire_lots":
		var n int
		err = db.QueryRowContext(ctx, `SELECT fn_expire_lots()`).Scan(&n)
		rowsAffected = int64(n)

	case "refresh_stats":
		// CONCURRENTLY: не блокирует читателей MV
		// (unique index idx_mv_daily_prod_stats_date_status существует, 0006)
		_, err = db.ExecContext(ctx, `SELECT fn_refresh_production_stats()`)

	case "idempotency_sweep":
		var res sql.Result
		res, err = db.ExecContext(ctx,
			`DELETE FROM idempotency_keys WHERE created_at < now() - interval '24 hours'`)
		if err == nil {
			rowsAffected, _ = res.RowsAffected()
		}
	}

	duration := time.Since(start).Milliseconds()

	// Журнал (сбой журналирования не фейлит задачу)
	var errArg any
	if err != nil {
		errArg = err.Error()
	}
	_, _ = db.ExecContext(ctx, `
		INSERT INTO maintenance_log (job_name, started_at, duration_ms, rows_affected, error)
		VALUES ($1, $2, $3, $4, $5)
	`, job, start, duration, rowsAffected, errArg)

	return err
}

func logFatal(format string, args ...any) {
	slog.New(slog.NewJSONHandler(os.Stderr, nil)).
		Error(fmt.Sprintf(format, args...))
	os.Exit(1)
}