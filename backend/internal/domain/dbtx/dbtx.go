// Package dbtx — минимальный контракт пула и транзакции.
//
// *sql.DB и *sql.Tx оба удовлетворяют этому интерфейсу, поэтому
// репозитарные методы принимают DBTX вместо конкретного типа и работают
// одинаково внутри транзакции и без неё.
package dbtx

import (
	"context"
	"database/sql"
)

// DBTX — общий контракт для *sql.DB и *sql.Tx.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}
