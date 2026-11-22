package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"canning-erp/internal/domain/user"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type UserRepository struct{}

func NewUserRepository() *UserRepository { return &UserRepository{} }

const userColumns = `
	id, email, password_hash, full_name, phone, locale, status,
	failed_login_count, locked_until, last_login_at,
	must_change_password, created_at, updated_at
`

func scanUser(row interface{ Scan(dest ...any) error }) (*user.User, error) {
	var u user.User
	var lockedUntil, lastLogin sql.NullTime
	var phone sql.NullString

	err := row.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &phone, &u.Locale, &u.Status,
		&u.FailedLoginCount, &lockedUntil, &lastLogin,
		&u.MustChangePassword, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, user.ErrNotFound
		}
		return nil, err
	}
	u.LockedUntil = nullableTimePtr(lockedUntil)
	u.LastLoginAt = nullableTimePtr(lastLogin)
	u.Phone = phone.String
	return &u, nil
}

// GetByEmail — поиск активного пользователя
func (r *UserRepository) GetByEmail(ctx context.Context, db *sql.DB, email string) (*user.User, error) {
	row := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT %s FROM users WHERE email = $1`, userColumns),
		email,
	)
	return scanUser(row)
}

// GetRoles — действующие роли пользователя (с учётом valid_from/valid_to)
func (r *UserRepository) GetRoles(ctx context.Context, db *sql.DB, userID uuid.UUID) ([]string, error) {
	query := `
		SELECT r.code
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1
		  AND ur.valid_from <= now()
		  AND (ur.valid_to IS NULL OR ur.valid_to > now())
	`
	rows, err := db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}
	defer rows.Close()

	var codes []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		codes = append(codes, c)
	}
	return codes, rows.Err()
}

// GetPermissions — агрегированные permissions пользователя по его ролям
func (r *UserRepository) GetPermissions(ctx context.Context, db *sql.DB, userID uuid.UUID) (map[string]bool, error) {
	query := `
		SELECT DISTINCT p.code
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1
		  AND ur.valid_from <= now()
		  AND (ur.valid_to IS NULL OR ur.valid_to > now())
	`
	rows, err := db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("get permissions: %w", err)
	}
	defer rows.Close()

	perms := make(map[string]bool)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		perms[code] = true
	}
	return perms, rows.Err()
}

// RecordFailedLogin — атомарный инкремент счётчика неудач + блокировка при превышении
func (r *UserRepository) RecordFailedLogin(ctx context.Context, db *sql.DB, userID uuid.UUID, maxAttempts int, lockDuration time.Duration) (locked bool, err error) {
	query := `
		UPDATE users
		SET failed_login_count = failed_login_count + 1,
		    locked_until = CASE
		        WHEN failed_login_count + 1 >= $2
		        THEN now() + ($3)::interval
		        ELSE locked_until
		    END,
		    updated_at = now(),
		    updated_by = 'auth_system'
		WHERE id = $1
		RETURNING failed_login_count + 1 >= $2
	`
	err = db.QueryRowContext(ctx, query, userID, maxAttempts, fmt.Sprintf("%d seconds", int(lockDuration.Seconds()))).Scan(&locked)
	return locked, err
}

// ResetFailedLogins — сброс счётчика при успешном входе
func (r *UserRepository) ResetFailedLogins(ctx context.Context, db *sql.DB, userID uuid.UUID) error {
	_, err := db.ExecContext(ctx, `
		UPDATE users
		SET failed_login_count = 0, locked_until = NULL, last_login_at = now(),
		    updated_at = now(), updated_by = 'auth_system'
		WHERE id = $1
	`, userID)
	return err
}