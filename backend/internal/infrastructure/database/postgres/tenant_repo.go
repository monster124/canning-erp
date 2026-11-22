package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"canning-erp/internal/domain/tenant"
)

type SuperAdminRepository struct {
	db *sql.DB
}

func NewSuperAdminRepository(db *sql.DB) *SuperAdminRepository {
	return &SuperAdminRepository{db: db}
}

func (r *SuperAdminRepository) Create(ctx context.Context, t *tenant.Tenant) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	now := time.Now()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO tenants (id, name, slug, db_name, dsn_encrypted, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
	`, t.ID, t.Name, t.Slug, t.DBName, t.DSNEncrypted, t.Status, now)
	if err != nil {
		return fmt.Errorf("insert tenant: %w", err)
	}
	return nil
}

func (r *SuperAdminRepository) GetByID(ctx context.Context, id uuid.UUID) (*tenant.Tenant, error) {
	return r.scanOne(ctx, `SELECT id, name, slug, db_name, dsn_encrypted, status, created_at, updated_at
		FROM tenants WHERE id = $1`, id)
}

func (r *SuperAdminRepository) GetBySlug(ctx context.Context, slug string) (*tenant.Tenant, error) {
	return r.scanOne(ctx, `SELECT id, name, slug, db_name, dsn_encrypted, status, created_at, updated_at
		FROM tenants WHERE slug = $1`, slug)
}

func (r *SuperAdminRepository) List(ctx context.Context) ([]*tenant.Tenant, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, slug, db_name, dsn_encrypted, status, created_at, updated_at
		FROM tenants ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	defer rows.Close()

	var out []*tenant.Tenant
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *SuperAdminRepository) Suspend(ctx context.Context, id uuid.UUID, reason string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE tenants SET status = $2, updated_at = now()
		WHERE id = $1 AND status <> $2
	`, id, tenant.StatusSuspended)
	if err != nil {
		return fmt.Errorf("suspend tenant: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return tenant.ErrNotFound
	}
	_ = reason // audit — в super_admin_audit_log, если таблица есть
	return nil
}

func (r *SuperAdminRepository) scanOne(ctx context.Context, q string, arg any) (*tenant.Tenant, error) {
	row := r.db.QueryRowContext(ctx, q, arg)
	t, err := scanTenant(row)
	if err == sql.ErrNoRows {
		return nil, tenant.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

func scanTenant(row rowScanner) (*tenant.Tenant, error) {
	var t tenant.Tenant
	if err := row.Scan(&t.ID, &t.Name, &t.Slug, &t.DBName, &t.DSNEncrypted, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *SuperAdminRepository) GetTenantBySubdomain(ctx context.Context, subdomain string) (*tenant.Tenant, error) {
	return r.GetBySlug(ctx, subdomain)
}
