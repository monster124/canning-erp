package tenant

import (
	"context"
	"crypto/rand"
	"log/slog"
	"regexp"

	"canning-erp/internal/domain/tenant"
	pkgerr "canning-erp/pkg/errors"
)

// DBManager — порт провижининга БД тенанта (реализация: postgres.DBProvisioner).
type DBManager interface {
	CreateDatabase(ctx context.Context, dbName, password string) error
	RunMigrations(ctx context.Context, dbName string) (int, error)
	CreateAdminUser(ctx context.Context, dbName, email, passwordHash, locale string) error
}

type ProvisionUseCase struct {
	Repo      tenant.SuperAdminRepository
	DBManager DBManager
	Encryptor tenant.PasswordEncryptor
	Hasher    tenant.PasswordHasher
	Logger    *slog.Logger
}

var slugRE = regexp.MustCompile(`^[a-z][a-z0-9_]{4,62}$`)

func (uc *ProvisionUseCase) Execute(ctx context.Context, in ProvisionInput) (*tenant.Tenant, error) {
	if !slugRE.MatchString(in.Slug) {
		return nil, pkgerr.New("invalid tenant slug: must match [a-z][a-z0-9_]{4,62}")
	}
	if in.AdminEmail == "" || in.AdminPass == "" {
		return nil, pkgerr.New("admin email and password are required")
	}

	dbName := "tenant_" + in.Slug
	locale := in.Locale
	if locale == "" {
		locale = "ru"
	}

	passHash, err := uc.Hasher.Hash(in.AdminPass)
	if err != nil {
		return nil, pkgerr.Wrap(err, "hash admin password")
	}

	dbPassword := generateDBPassword()
	encrypted, err := uc.Encryptor.Encrypt(dbPassword)
	if err != nil {
		return nil, pkgerr.Wrap(err, "encrypt db password")
	}

	if err := uc.DBManager.CreateDatabase(ctx, dbName, dbPassword); err != nil {
		return nil, pkgerr.Wrap(err, "create tenant database")
	}
	if _, err := uc.DBManager.RunMigrations(ctx, dbName); err != nil {
		return nil, pkgerr.Wrap(err, "run tenant migrations")
	}
	if err := uc.DBManager.CreateAdminUser(ctx, dbName, in.AdminEmail, passHash, locale); err != nil {
		return nil, pkgerr.Wrap(err, "create tenant admin user")
	}

	t := &tenant.Tenant{
		Name:         in.Name,
		Slug:         in.Slug,
		Code:         in.Slug,
		Subdomain:    in.Slug,
		DBName:       dbName,
		DSNEncrypted: encrypted,
		Status:       tenant.StatusActive,
	}
	if err := uc.Repo.Create(ctx, t); err != nil {
		if pkgerr.IsConflict(err) {
			return nil, pkgerr.Wrap(err, "tenant already exists")
		}
		return nil, pkgerr.Wrap(err, "persist tenant")
	}

	uc.Logger.Info("tenant provisioned", "slug", in.Slug, "db", dbName, "admin", in.AdminEmail)
	return t, nil
}

func generateDBPassword() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	out := make([]byte, 32)
	for i := range b {
		out[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(out)
}
