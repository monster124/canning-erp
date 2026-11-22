package user

import (
	"context"
	"database/sql"
)

// Repository — порт пользователей тенанта.
type Repository interface {
	GetByEmail(ctx context.Context, db *sql.DB, email string) (*User, error)
	GetByID(ctx context.Context, db *sql.DB, id string) (*User, error)
	UpdatePassword(ctx context.Context, db *sql.DB, id, passwordHash string) error
	UpdateLastLogin(ctx context.Context, db *sql.DB, id string) error
	IncrementFailedLogins(ctx context.Context, db *sql.DB, id string) error
	ResetFailedLogins(ctx context.Context, db *sql.DB, id string) error
}
