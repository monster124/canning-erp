package idempotency

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrInFlight — запрос с этим ключом выполняется прямо сейчас
	// (свежая запись 'processing').
	ErrInFlight = errors.New("request with same idempotency key is in flight")
)

// Response — закэшированный ответ для реплея
type Response struct {
	Status      int
	Body        []byte // nil → тело не кэшировано (превышен лимит)
	RequestHash string
}

// Store — порт. Реализация в infrastructure/database/postgres.
// Определён в нейтральном пакете, чтобы избежать цикла импортов
// (middleware → postgres уже существует; postgres → middleware — нет).
type Store interface {
	// TryAcquire:
	//   (nil, nil)          — вы владелец, выполняйте хендлер
	//   (*Response, nil)    — ключ завершён, реплейте ответ
	//   (nil, ErrInFlight)  — выполняется другим запросом
	TryAcquire(ctx context.Context, db *sql.DB, key, tenantID uuid.UUID, endpoint, requestHash, createdBy string) (*Response, error)

	// WaitForCompletion — bounded-поллинг завершения (double-tap UX)
	WaitForCompletion(ctx context.Context, db *sql.DB, key, tenantID uuid.UUID, timeout time.Duration) (*Response, error)

	// Complete — фиксация ответа (status < 500)
	Complete(ctx context.Context, db *sql.DB, key, tenantID uuid.UUID, status int, body []byte) error

	// Release — удаление 'processing'-записи после 5xx (разрешить ретрай)
	Release(ctx context.Context, db *sql.DB, key, tenantID uuid.UUID) error
}