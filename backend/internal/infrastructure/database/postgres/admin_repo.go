package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	adminapp "canning-erp/internal/application/admin"
	"canning-erp/internal/domain/user"
	"github.com/google/uuid"
)

type AdminRepository struct{}

func NewAdminRepository() *AdminRepository { return &AdminRepository{} }

func (r *AdminRepository) CreateUser(
	ctx context.Context, db *sql.DB, u *user.User, roleIDs []uuid.UUID,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, full_name, phone, locale,
		                   status, must_change_password, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, false, $8, $8)
	`, u.ID, u.Email, u.PasswordHash, u.FullName, nullableString(u.Phone),
		u.Locale, u.Status, u.CreatedBy)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}

	for _, roleID := range roleIDs {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_roles (user_id, role_id, granted_by)
			VALUES ($1, $2, $3)
		`, u.ID, roleID, u.CreatedBy)
		if err != nil {
			return fmt.Errorf("assign role %s: %w", roleID, err)
		}
	}

	return tx.Commit()
}

func (r *AdminRepository) GetUserByID(
	ctx context.Context, db *sql.DB, id uuid.UUID,
) (*user.User, error) {
	var u user.User
	err := db.QueryRowContext(ctx, `
		SELECT id, email, full_name, status FROM users WHERE id = $1
	`, id).Scan(&u.ID, &u.Email, &u.FullName, &u.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, user.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *AdminRepository) GetUserByEmail(
	ctx context.Context, db *sql.DB, email string,
) (*user.User, error) {
	var u user.User
	err := db.QueryRowContext(ctx, `
		SELECT id, email, full_name, status FROM users WHERE email = $1
	`, email).Scan(&u.ID, &u.Email, &u.FullName, &u.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, user.ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *AdminRepository) ListUsers(
	ctx context.Context, db *sql.DB, f adminapp.UserFilter,
) ([]*user.User, int, error) {

	var conditions []string
	var args []any
	idx := 1

	if f.Search != "" {
		conditions = append(conditions, fmt.Sprintf("(email ILIKE $%d OR full_name ILIKE $%d)", idx, idx))
		args = append(args, "%"+f.Search+"%")
		idx++
	}
	if f.Active != nil {
		if *f.Active {
			conditions = append(conditions, "status = 'active'")
		} else {
			conditions = append(conditions, "status != 'active'")
		}
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	if err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT count(*) FROM users %s`, where), args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit, offset := normalizePage(f.Limit, f.Offset)
	query := fmt.Sprintf(`
		SELECT u.id, u.email, u.full_name, u.phone, u.locale, u.status,
		       u.last_login_at, u.must_change_password, u.created_at,
		       COALESCE(
		           (SELECT json_agg(json_build_object('id', r.id, 'code', r.code, 'name', r.name))
		            FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		            WHERE ur.user_id = u.id
		              AND ur.valid_from <= now()
		              AND (ur.valid_to IS NULL OR ur.valid_to > now())),
		           '[]'::json
		       ) AS roles
		FROM users u %s
		ORDER BY u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	type UserWithRoles struct {
		user.User
		Roles []adminapp.Role
	}
	var result []*user.User

	for rows.Next() {
		var u user.User
		var phone sql.NullString
		var lastLogin sql.NullTime
		var rolesJSON []byte

		if err := rows.Scan(&u.ID, &u.Email, &u.FullName, &phone, &u.Locale,
			&u.Status, &lastLogin, &u.MustChangePassword, &u.CreatedAt, &rolesJSON); err != nil {
			return nil, 0, err
		}
		u.Phone = phone.String
		if lastLogin.Valid {
			t := lastLogin.Time
			u.LastLoginAt = &t
		}
		result = append(result, &u)
	}
	return result, total, rows.Err()
}

func (r *AdminRepository) SetUserActive(
	ctx context.Context, db *sql.DB, id uuid.UUID, active bool, updatedBy string,
) error {
	status := "active"
	if !active {
		status = "disabled"
	}
	res, err := db.ExecContext(ctx, `
		UPDATE users SET status = $2, updated_at = now(), updated_by = $3 WHERE id = $1
	`, id, status, updatedBy)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return user.ErrNotFound
	}
	return nil
}

func (r *AdminRepository) SetUserRoles(
	ctx context.Context, db *sql.DB, userID uuid.UUID, roleIDs []uuid.UUID, grantedBy string,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Закрыть текущие роли (valid_to = now) — историчность
	_, err = tx.ExecContext(ctx, `
		UPDATE user_roles
		SET valid_to = now()
		WHERE user_id = $1 AND valid_to IS NULL
	`, userID)
	if err != nil {
		return fmt.Errorf("close current roles: %w", err)
	}

	for _, roleID := range roleIDs {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_roles (user_id, role_id, granted_by, valid_from)
			VALUES ($1, $2, $3, now())
		`, userID, roleID, grantedBy)
		if err != nil {
			return fmt.Errorf("assign role %s: %w", roleID, err)
		}
	}

	return tx.Commit()
}

func (r *AdminRepository) SetTempPassword(
	ctx context.Context, db *sql.DB, userID uuid.UUID, passwordHash, updatedBy string,
) error {
	res, err := db.ExecContext(ctx, `
		UPDATE users
		SET password_hash = $2,
		    must_change_password = true,
		    failed_login_count = 0,
		    locked_until = NULL,
		    password_changed_at = now(),
		    updated_at = now(),
		    updated_by = $3
		WHERE id = $1
	`, userID, passwordHash, updatedBy)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return user.ErrNotFound
	}
	return nil
}

func (r *AdminRepository) ListRoles(
	ctx context.Context, db *sql.DB,
) ([]adminapp.Role, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, code, name FROM roles ORDER BY code
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roles []adminapp.Role
	for rows.Next() {
		var role adminapp.Role
		if err := rows.Scan(&role.ID, &role.Code, &role.Name); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (r *AdminRepository) ListAuthAudit(
	ctx context.Context, db *sql.DB, f adminapp.AuditFilter,
) ([]adminapp.AuditEntry, int, error) {

	var conditions []string
	var args []any
	idx := 1

	if f.UserID != nil {
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", idx))
		args = append(args, *f.UserID)
		idx++
	}
	if f.EventType != "" {
		conditions = append(conditions, fmt.Sprintf("event_type = $%d", idx))
		args = append(args, f.EventType)
		idx++
	}
	if f.DateFrom != nil {
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", idx))
		args = append(args, *f.DateFrom)
		idx++
	}
	if f.DateTo != nil {
		conditions = append(conditions, fmt.Sprintf("created_at < $%d", idx))
		args = append(args, f.DateTo)
		idx++
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	if err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT count(*) FROM auth_audit_log %s`, where), args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit, offset := normalizePage(f.Limit, f.Offset)
	query := fmt.Sprintf(`
		SELECT id, user_id, email_attempted, event_type,
		       COALESCE(ip_address::text, ''), COALESCE(user_agent, ''),
		       details, created_at
		FROM auth_audit_log %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var entries []adminapp.AuditEntry
	for rows.Next() {
		var e adminapp.AuditEntry
		var userID sql.NullString
		var details []byte
		if err := rows.Scan(&e.ID, &userID, &e.EmailAttempted, &e.EventType,
			&e.IPAddress, &e.UserAgent, &details, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		if userID.Valid {
			id, _ := uuid.Parse(userID.String)
			e.UserID = &id
		}
		if details != nil {
			e.Details = details
		}
		entries = append(entries, e)
	}
	return entries, total, rows.Err()
}