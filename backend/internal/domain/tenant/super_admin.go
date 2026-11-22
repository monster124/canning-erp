package tenant

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type SuperAdminUser struct {
	ID                uuid.UUID
	Email             string
	PasswordHash      string
	FullName          string
	Role              string // admin | superadmin
	IsActive          bool
	FailedLoginCount  int
	LockedUntil       *time.Time
	MustChangePassword bool
	LastLoginAt       *time.Time
}

type SuperAdminRefreshToken struct {
	ID           uuid.UUID
	SuperAdminID uuid.UUID
	TokenHash    string
	DeviceInfo   string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	ReplacedBy   *uuid.UUID
}

// SuperAdminAuthRepository — порт (реализация в infrastructure,
// работает с Super Admin DB, НЕ с tenant DB)
type SuperAdminAuthRepository interface {
	GetSuperAdminByEmail(ctx context.Context, db *sql.DB, email string) (*SuperAdminUser, error)
	RecordFailedLogin(ctx context.Context, db *sql.DB, id uuid.UUID, maxAttempts int, lock time.Duration) (locked bool, err error)
	ResetFailedLogins(ctx context.Context, db *sql.DB, id uuid.UUID) error

	StoreRefreshToken(ctx context.Context, db *sql.DB, t *SuperAdminRefreshToken, ip string) error
	FindValidRefreshToken(ctx context.Context, db *sql.DB, tokenHash string) (*SuperAdminRefreshToken, error)
	RotateRefreshToken(ctx context.Context, db *sql.DB, oldID uuid.UUID, newToken *SuperAdminRefreshToken) error
	RevokeAllForSuperAdmin(ctx context.Context, db *sql.DB, superAdminID uuid.UUID) error

	WriteAuthAudit(ctx context.Context, db *sql.DB, id *uuid.UUID, email, event, ip, userAgent string, details map[string]any) error
}
