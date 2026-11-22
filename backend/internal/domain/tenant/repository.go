package tenant

import (
	"context"

	"github.com/google/uuid"
)

// SuperAdminRepository — порт (интерфейс) для работы с Super Admin DB
// Реализуется в infrastructure/database/postgres
type SuperAdminRepository interface {
	Create(ctx context.Context, t *Tenant) error
	GetByID(ctx context.Context, id uuid.UUID) (*Tenant, error)
	GetTenantBySubdomain(ctx context.Context, subdomain string) (*Tenant, error)
	GetBySlug(ctx context.Context, slug string) (*Tenant, error)
	List(ctx context.Context) ([]*Tenant, error)
	Suspend(ctx context.Context, id uuid.UUID, reason string) error

	// Алиасы под pool.go, если он зовёт другие имена:
	GetTenantByID(ctx context.Context, id uuid.UUID) (*Tenant, error)
	GetDatabaseConfig(ctx context.Context, id uuid.UUID) (*DatabaseConfig, error)
}

type DatabaseConfig struct {
	DBHost         string
	DBPort         int
	DBName         string
	DBPasswordEnc  string
}
