package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"canning-erp/internal/domain/tenant"
	"github.com/google/uuid"
)

type SuperAdminAuthRepository struct{}

func NewSuperAdminAuthRepository() *SuperAdminAuthRepository {
	return &SuperAdminAuthRepository{}
}

func (r *SuperAdminAuthRepository) GetSuperAdminByEmail(
	ctx context.Context, db *sql.DB, email string,
) (*tenant.SuperAdminUser, error) {
	var u tenant.SuperAdminUser
	var lockedUntil, lastLogin sql.NullTime

	err := db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, full_name, role, is_active,
		       failed_login_count, locked_until, must_change_password, last_login_at
		FROM super_admin_users WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Role, &u.IsActive,
		&u.FailedLoginCount, &lockedUntil, &u.MustChangePassword, &lastLogin,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, tenant.ErrSuperAdminNotFound
		}
		return nil, fmt.Errorf("get super admin: %w", err)
	}
	if lockedUntil.Valid {
		u.LockedUntil = &lockedUntil.Time
	}
	if lastLogin.Valid {
		u.LastLoginAt = &lastLogin.Time
	}
	return &u, nil
}

func (r *SuperAdminAuthRepository) RecordFailedLogin(
	ctx context.Context, db *sql.DB, id uuid.UUID, maxAttempts int, lock time.Duration,
) (bool, error) {
	var locked bool
	err := db.QueryRowContext(ctx, `
		UPDATE super_admin_users
		SET failed_login_count = failed_login_count + 1,
		    locked_until = CASE
		        WHEN failed_login_count + 1 >= $2 THEN now() + ($3)::interval
		        ELSE locked_until END
		WHERE id = $1
		RETURNING failed_login_count >= $2
	`, id, maxAttempts, fmt.Sprintf("%d seconds", int(lock.Seconds()))).Scan(&locked)
	return locked, err
}

func (r *SuperAdminAuthRepository) ResetFailedLogins(ctx context.Context, db *sql.DB, id uuid.UUID) error {
	_, err := db.ExecContext(ctx, `
		UPDATE super_admin_users
		SET failed_login_count = 0, locked_until = NULL, last_login_at = now()
		WHERE id = $1
	`, id)
	return err
}

func (r *SuperAdminAuthRepository) StoreRefreshToken(
	ctx context.Context, db *sql.DB, t *tenant.SuperAdminRefreshToken, ip string,
) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO super_admin_refresh_tokens
			(id, super_admin_id, token_hash, device_info, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::inet, $6)
	`, t.ID, t.SuperAdminID, t.TokenHash, t.DeviceInfo, ip, t.ExpiresAt)
	return err
}

func (r *SuperAdminAuthRepository) FindValidRefreshToken(
	ctx context.Context, db *sql.DB, tokenHash string,
) (*tenant.SuperAdminRefreshToken, error) {
	var t tenant.SuperAdminRefreshToken
	var revokedAt sql.NullTime
	var replacedBy sql.NullString
	var device sql.NullString

	err := db.QueryRowContext(ctx, `
		SELECT id, super_admin_id, token_hash, device_info, expires_at, revoked_at, replaced_by
		FROM super_admin_refresh_tokens
		WHERE token_hash = $1
	`, tokenHash).Scan(&t.ID, &t.SuperAdminID, &t.TokenHash, &device, &t.ExpiresAt, &revokedAt, &replacedBy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, tenant.ErrSuperAdminRefreshInvalid
		}
		return nil, err
	}
	t.DeviceInfo = device.String
	if revokedAt.Valid {
		t.RevokedAt = &revokedAt.Time
	}
	if replacedBy.Valid {
		id, _ := uuid.Parse(replacedBy.String)
		t.ReplacedBy = &id
	}
	return &t, nil
}

func (r *SuperAdminAuthRepository) RotateRefreshToken(
	ctx context.Context, db *sql.DB, oldID uuid.UUID, newToken *tenant.SuperAdminRefreshToken,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		UPDATE super_admin_refresh_tokens
		SET revoked_at = now(), replaced_by = $2
		WHERE id = $1 AND revoked_at IS NULL
	`, oldID, newToken.ID)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO super_admin_refresh_tokens
			(id, super_admin_id, token_hash, device_info, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, newToken.ID, newToken.SuperAdminID, newToken.TokenHash, newToken.DeviceInfo, newToken.ExpiresAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *SuperAdminAuthRepository) RevokeAllForSuperAdmin(
	ctx context.Context, db *sql.DB, superAdminID uuid.UUID,
) error {
	_, err := db.ExecContext(ctx, `
		UPDATE super_admin_refresh_tokens
		SET revoked_at = now()
		WHERE super_admin_id = $1 AND revoked_at IS NULL
	`, superAdminID)
	return err
}

func (r *SuperAdminAuthRepository) WriteAuthAudit(
	ctx context.Context, db *sql.DB, id *uuid.UUID, email, event, ip, userAgent string, details map[string]any,
) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO super_admin_auth_audit_log
			(super_admin_id, email_attempted, event_type, ip_address, user_agent, details)
		VALUES (NULLIF($1::text, '')::uuid, $2, $3, NULLIF($4, '')::inet, $5, $6)
	`, uuidPtrToString(id), email, event, ip, userAgent, jsonbOrNull(details))
	return err
}

func uuidPtrToString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}