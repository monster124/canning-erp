package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"canning-erp/internal/domain/idempotency"
	"github.com/google/uuid"
)

type IdempotencyStore struct {
	staleAfter  time.Duration // владелец завис → takeover
	sweepChance float64       // вероятность ленивой очистки на запрос
}

func NewIdempotencyStore(staleAfter time.Duration) *IdempotencyStore {
	if staleAfter <= 0 {
		staleAfter = 60 * time.Second
	}
	return &IdempotencyStore{staleAfter: staleAfter, sweepChance: 0.01}
}

// ================================================================
// TryAcquire — INSERT-first: composite PK — единственный арбитр
// владения. Никакие SELECT-then-INSERT гонки невозможны.
// ================================================================

func (s *IdempotencyStore) TryAcquire(
	ctx context.Context, db *sql.DB,
	key, tenantID uuid.UUID, endpoint, requestHash, createdBy string,
) (*idempotency.Response, error) {

	s.maybeSweep(ctx, db)

	// Максимум 2 попытки: вторая — после takeover устаревшей записи
	for attempt := 0; attempt < 2; attempt++ {
		res, err := db.ExecContext(ctx, `
			INSERT INTO idempotency_keys (key, tenant_id, endpoint, request_hash, status, created_by)
			VALUES ($1, $2, $3, $4, 'processing', $5)
			ON CONFLICT (key, tenant_id) DO NOTHING
		`, key, tenantID, endpoint, requestHash, createdBy)
		if err != nil {
			return nil, fmt.Errorf("idempotency insert: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return nil, nil // acquired — вы владелец
		}

		// Ключ существует — инспекция
		resp, state, createdAt, err := s.readRow(ctx, db, key, tenantID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue // строку удалили (release) между INSERT и SELECT — ретрай
			}
			return nil, err
		}

		if state == "completed" {
			return resp, nil
		}

		// 'processing': устарела? (владелец умер до Complete)
		if time.Since(createdAt) > s.staleAfter {
			del, err := db.ExecContext(ctx, `
				DELETE FROM idempotency_keys
				WHERE key = $1 AND tenant_id = $2 AND status = 'processing'
				  AND created_at < now() - ($3)::interval
			`, key, tenantID, fmt.Sprintf("%d seconds", int(s.staleAfter.Seconds())))
			if err == nil {
				if n, _ := del.RowsAffected(); n == 1 {
					continue // takeover — повторный INSERT
				}
			}
			// Не удалось (конкурентный takeover) → in-flight
		}
		return nil, idempotency.ErrInFlight
	}
	return nil, idempotency.ErrInFlight
}

// WaitForCompletion — поллинг каждые 100мс до timeout.
// NoRows (владелец 5xx-нулся и released) → ErrInFlight → клиент ретраит.
func (s *IdempotencyStore) WaitForCompletion(
	ctx context.Context, db *sql.DB,
	key, tenantID uuid.UUID, timeout time.Duration,
) (*idempotency.Response, error) {

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}

		resp, state, _, err := s.readRow(ctx, db, key, tenantID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, idempotency.ErrInFlight
			}
			return nil, err
		}
		if state == "completed" {
			return resp, nil
		}
	}
	return nil, idempotency.ErrInFlight
}

func (s *IdempotencyStore) Complete(
	ctx context.Context, db *sql.DB,
	key, tenantID uuid.UUID, status int, body []byte,
) error {
	var bodyArg any
	if body != nil {
		bodyArg = string(body)
	}
	_, err := db.ExecContext(ctx, `
		UPDATE idempotency_keys
		SET status = 'completed',
		    response_status = $3,
		    response_body = $4,
		    completed_at = now()
		WHERE key = $1 AND tenant_id = $2
	`, key, tenantID, status, bodyArg)
	return err
}

func (s *IdempotencyStore) Release(
	ctx context.Context, db *sql.DB, key, tenantID uuid.UUID,
) error {
	_, err := db.ExecContext(ctx, `
		DELETE FROM idempotency_keys
		WHERE key = $1 AND tenant_id = $2 AND status = 'processing'
	`, key, tenantID)
	return err
}

// ================================================================
// Helpers
// ================================================================

func (s *IdempotencyStore) readRow(
	ctx context.Context, db *sql.DB, key, tenantID uuid.UUID,
) (*idempotency.Response, string, time.Time, error) {

	var state string
	var createdAt time.Time
	var respStatus sql.NullInt64
	var body sql.NullString
	var hash string

	err := db.QueryRowContext(ctx, `
		SELECT status, response_status, response_body, request_hash, created_at
		FROM idempotency_keys
		WHERE key = $1 AND tenant_id = $2
	`, key, tenantID).Scan(&state, &respStatus, &body, &hash, &createdAt)
	if err != nil {
		return nil, "", time.Time{}, err
	}

	resp := &idempotency.Response{RequestHash: hash}
	if respStatus.Valid {
		resp.Status = int(respStatus.Int64)
	}
	if body.Valid {
		resp.Body = []byte(body.String)
	}
	return resp, state, createdAt, nil
}

// maybeSweep — ленивая вероятностная очистка (1% запросов).
// Stateless: работает per-tenant-DB без центральной координации.
// Дублируется pg_cron-задачей в Шаге 13.
func (s *IdempotencyStore) maybeSweep(ctx context.Context, db *sql.DB) {
	if rand.Float64() >= s.sweepChance {
		return
	}
	_, _ = db.ExecContext(ctx,
		`DELETE FROM idempotency_keys WHERE created_at < now() - interval '24 hours'`)
}