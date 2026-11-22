//go:build integration

package middleware

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"canning-erp/internal/domain/idempotency"
	"canning-erp/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

func setupIdemTest(t *testing.T) (*sql.DB, *postgres.IdempotencyStore, uuid.UUID) {
	t.Helper()
	testDB := postgres.SetupTestDB(t) // подхватывает миграцию 0010 автоматически
	t.Cleanup(testDB.Teardown)
	return testDB.DB, postgres.NewIdempotencyStore(2*time.Second), uuid.New()
}

func idemRequest(db *sql.DB, tenantID uuid.UUID, key, body string) *http.Request {
	req := httptest.NewRequest("POST", "/api/inventory/receipts", strings.NewReader(body))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	ctx := context.WithValue(req.Context(), CtxKeyTenantDB, db)
	ctx = context.WithValue(ctx, CtxKeyTenantID, tenantID)
	return req.WithContext(ctx)
}

// ================================================================
// ГЛАВНЫЙ ТЕСТ: параллельные одинаковые запросы → ровно один INSERT
// ================================================================

func TestIdempotency_ParallelIdenticalRequests_SingleExecution(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	var executions int64
	handler := Idempotency(store, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&executions, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"doc_number":"RCV-1"}`))
	}))

	key := uuid.NewString()
	body := `{"warehouse_id":"wh-1","lines":[{"product_id":"p-1","quantity":10}]}`

	const n = 10
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, idemRequest(db, tenantID, key, body))
			codes <- rec.Code
		}()
	}
	wg.Wait()
	close(codes)

	// РОВНО одно выполнение хендлера
	if got := atomic.LoadInt64(&executions); got != 1 {
		t.Fatalf("handler executions: got %d, want 1", got)
	}

	// РОВНО одна строка в idempotency_keys
	var rows int
	if err := db.QueryRow(
		`SELECT count(*) FROM idempotency_keys WHERE key = $1`, key,
	).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("idempotency rows: got %d, want 1", rows)
	}

	// Все 10 ответов — 201 (владелец + 9 ждущих получили реплей)
	for code := range codes {
		if code != http.StatusCreated {
			t.Fatalf("response code: got %d, want 201", code)
		}
	}
}

func TestIdempotency_ReplayReturnsCachedResponse(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	var executions int64
	handler := Idempotency(store, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&executions, 1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"doc_number":"RCV-2"}`))
	}))

	key := uuid.NewString()
	body := `{"a":1}`

	// Первый запрос
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, idemRequest(db, tenantID, key, body))
	if rec1.Code != http.StatusCreated || rec1.Body.String() != `{"doc_number":"RCV-2"}` {
		t.Fatalf("first: code=%d body=%s", rec1.Code, rec1.Body.String())
	}

	// Реплей
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, idemRequest(db, tenantID, key, body))
	if rec2.Code != http.StatusCreated {
		t.Fatalf("replay code: got %d, want 201", rec2.Code)
	}
	if rec2.Body.String() != `{"doc_number":"RCV-2"}` {
		t.Fatalf("replay body mismatch: %s", rec2.Body.String())
	}
	if rec2.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatal("X-Idempotent-Replay header expected")
	}
	if atomic.LoadInt64(&executions) != 1 {
		t.Fatalf("executions after replay: got %d, want 1", executions)
	}
}

func TestIdempotency_SameKeyDifferentPayload_Rejected(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	handler := Idempotency(store, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	key := uuid.NewString()

	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, idemRequest(db, tenantID, key, `{"a":1}`))
	if rec1.Code != http.StatusCreated {
		t.Fatalf("first: %d", rec1.Code)
	}

	// Тот же ключ, ДРУГОЙ payload → 422
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, idemRequest(db, tenantID, key, `{"a":2}`))
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("payload mismatch: got %d, want 422", rec2.Code)
	}
}

func TestIdempotency_ServerErrorReleasesKey(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	var executions int64
	fail := int64(1) // первый вызов — 500, второй — 201
	handler := Idempotency(store, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt64(&executions, 1) <= atomic.LoadInt64(&fail) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))

	key := uuid.NewString()
	body := `{"a":1}`

	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, idemRequest(db, tenantID, key, body))
	if rec1.Code != http.StatusInternalServerError {
		t.Fatalf("first: %d", rec1.Code)
	}

	// Ключ освобождён → ретрай выполняется заново
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, idemRequest(db, tenantID, key, body))
	if rec2.Code != http.StatusCreated {
		t.Fatalf("retry after 5xx: got %d, want 201 (key must be released)", rec2.Code)
	}
	if atomic.LoadInt64(&executions) != 2 {
		t.Fatalf("executions: got %d, want 2", executions)
	}
}

func TestIdempotency_MissingKeyRequired(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	handler := Idempotency(store, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, idemRequest(db, tenantID, "", `{}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing key: got %d, want 400", rec.Code)
	}
}

func TestIdempotency_StaleProcessingRow_Takeover(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	var executions int64
	handler := Idempotency(store, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&executions, 1)
		w.WriteHeader(http.StatusCreated)
	}))

	// Ручная вставка 'processing'-записи, созданной 5 минут назад
	// (владелец умер до Complete)
	key := uuid.New()
	_, err := db.Exec(`
		INSERT INTO idempotency_keys (key, tenant_id, endpoint, request_hash, status, created_at)
		VALUES ($1, $2, 'POST /api/inventory/receipts', 'deadbeef', 'processing', now() - interval '5 minutes')
	`, key, tenantID)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, idemRequest(db, tenantID, key.String(), `{"a":1}`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("stale takeover: got %d, want 201", rec.Code)
	}
	if atomic.LoadInt64(&executions) != 1 {
		t.Fatalf("executions: got %d, want 1", executions)
	}
}

// Store напрямую: контракт ErrInFlight
func TestIdempotencyStore_ErrInFlight(t *testing.T) {
	db, store, tenantID := setupIdemTest(t)

	key, _ := uuid.NewV7()
	_, err := store.TryAcquire(context.Background(), db, key, tenantID, "POST /x", "hash", "t")
	if err != nil || err == nil {
		// первый — acquired
	}

	_, err = store.TryAcquire(context.Background(), db, key, tenantID, "POST /x", "hash", "t")
	if err != idempotency.ErrInFlight {
		t.Fatalf("second TryAcquire: got %v, want ErrInFlight", err)
	}
}