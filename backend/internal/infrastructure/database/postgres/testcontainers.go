//go:build integration

package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	_ "github.com/lib/pq"
)

// TestDB — обёртка над testcontainers PostgreSQL
type TestDB struct {
	Container testcontainers.Container
	DB        *sql.DB
}

// SetupTestDB — запускает PostgreSQL контейнер и накатывает миграции
//
// Использование:
//   func TestSomething(t *testing.T) {
//       testDB := SetupTestDB(t)
//       defer testDB.Teardown()
//       db := testDB.DB
//       // ... тесты
//   }
func SetupTestDB(t *testing.T) *TestDB {
	t.Helper()
	ctx := context.Background()

	// Запуск PostgreSQL 16 контейнера
	container, err := postgres.RunContainer(ctx,
		testcontainers.WithImage("postgres:16-alpine"),
		postgres.WithDatabase("erp_test"),
		postgres.WithUsername("erp_test"),
		postgres.WithPassword("erp_test_pass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	// Получение connection string
	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("failed to get connection string: %v", err)
	}

	// Открытие подключения
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}

	// Ожидание готовности
	if err := waitForDB(ctx, db); err != nil {
		t.Fatalf("db not ready: %v", err)
	}

	// Накатывание миграций
	migrationsPath := findMigrationsPath()
	if err := runMigrations(ctx, db, migrationsPath); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	return &TestDB{
		Container: container,
		DB:        db,
	}
}

// Teardown — остановка контейнера
func (tdb *TestDB) Teardown() {
	if tdb.DB != nil {
		tdb.DB.Close()
	}
	if tdb.Container != nil {
		_ = tdb.Container.Terminate(context.Background())
	}
}

// TruncateAll — очистка всех таблиц между тестами
func (tdb *TestDB) TruncateAll(t *testing.T) {
	t.Helper()

	tables := []string{
		"stock_movements", "stock_lots", "stock_balances",
		"receipt_lines", "receipt_documents",
		"issue_lines", "issue_documents",
		"transfer_lines", "transfer_documents",
		"count_lines", "count_sheets",
		"material_consumptions", "quality_checks",
		"production_operations", "production_batches", "production_orders",
		"mrp_incoming_supplies", "mrp_recommendations", "mrp_requirements", "mrp_runs",
		"supplier_products", "products", "product_categories",
		"suppliers", "customers", "warehouses", "storage_locations",
		"uom_units", "uom_categories", "organizations",
		"user_roles", "role_permissions", "roles", "permissions",
		"users", "auth_audit_log",
	}

	for _, table := range tables {
		_, _ = tdb.DB.Exec(fmt.Sprintf("TRUNCATE TABLE %s CASCADE", table))
	}
}

func waitForDB(ctx context.Context, db *sql.DB) error {
	for i := 0; i < 30; i++ {
		if err := db.PingContext(ctx); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("db not ready after 30s")
}

func findMigrationsPath() string {
	// Поиск директории миграций относительно тестового файла
	candidates := []string{
		"../../../migrations/tenant",
		"../../../../migrations/tenant",
		"./migrations/tenant",
	}
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			return abs
		}
	}
	return ""
}

func runMigrations(ctx context.Context, db *sql.DB, migrationsPath string) error {
	if migrationsPath == "" {
		return fmt.Errorf("migrations path not found")
	}

	// Используем golang-migrate
	// Альтернатива: чтение .up.sql файлов и последовательное выполнение
	entries, err := os.ReadDir(migrationsPath)
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}

		content, err := os.ReadFile(filepath.Join(migrationsPath, name))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}

		if _, err := db.ExecContext(ctx, string(content)); err != nil {
			return fmt.Errorf("exec migration %s: %w", name, err)
		}
	}

	return nil
}