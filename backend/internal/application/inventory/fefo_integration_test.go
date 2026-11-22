//go:build integration

package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

// TestFEFOAllocate_Concurrent — проверка блокировок при параллельном списании
//
// Сценарий:
//   1. Создаём партию с qty=100
//   2. Запускаем 2 горутины, каждая пытается списать 80
//   3. Только одна должна успешно списать, вторая — ErrInsufficientStock
//
// Требует PostgreSQL (testcontainers или локальный).
//
//go:build integration
func TestFEFOAllocate_Concurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	// Setup: создаём тестовые данные
	ctx := context.Background()
	productID := uuid.New()
	whID := uuid.New()
	locID := uuid.New()
	uomID := uuid.New()
	lotID := uuid.New()

	// ... (вставка product, warehouse, location, uom, lot с qty=100)

	// Запускаем 2 параллельных списания по 80
	type result struct {
		err error
	}

	results := make(chan result, 2)

	for i := 0; i < 2; i++ {
		go func() {
			tx, err := db.BeginTx(ctx, &sql.TxOptions{
				Isolation: sql.LevelRepeatableRead,
			})
			if err != nil {
				results <- result{err: err}
				return
			}
			defer tx.Rollback()

			fefo := NewFEFOService(nil)
			_, err = fefo.Allocate(ctx, tx, domainInv.FEFORequest{
				ProductID: productID, WarehouseID: whID,
				Quantity: 80, UOMID: uomID,
			})

			if err != nil {
				results <- result{err: err}
				return
			}

			// Имитируем списание
			_, _ = tx.ExecContext(ctx, `
				UPDATE stock_lots SET qty_available = qty_available - 80 WHERE id = $1
			`, lotID)

			err = tx.Commit()
			results <- result{err: err}
		}()
	}

	// Собираем результаты
	var successCount, failCount int
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err == nil {
			successCount++
		} else {
			failCount++
		}
	}

	// Только одна транзакция должна успешно списать
	if successCount != 1 {
		t.Fatalf("expected 1 success, got %d (fail=%d)", successCount, failCount)
	}
	if failCount != 1 {
		t.Fatalf("expected 1 failure, got %d", failCount)
	}

	t.Logf("concurrent test passed: %d success, %d blocked", successCount, failCount)
}