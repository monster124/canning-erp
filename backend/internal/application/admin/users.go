package admin

import (
	"context"
	"errors"
	"log/slog"

	"canning-erp/internal/domain/tenant"
	"canning-erp/internal/domain/user"
	pkgerr "canning-erp/pkg/errors"
)

var (
	ErrCannotDeactivateSelf    = errors.New("cannot deactivate own account")
	ErrCannotResetOwnPassword  = errors.New("cannot reset own password via this endpoint")
)

// UserRepository — порт (реализация: postgres.AdminRepository).
type UserRepository interface {
	Create(ctx context.Context, u *user.User, roleIDs []string) error
	GetByID(ctx context.Context, id string) (*user.User, error)
	List(ctx context.Context, limit, offset int) ([]*user.User, int, error)
	UpdateStatus(ctx context.Context, id, status, updatedBy string) error
	ResetPassword(ctx context.Context, id, passwordHash, updatedBy string) error
}

type UsersUseCase struct {
	repo   UserRepository
	hasher tenant.PasswordHasher // ← доменный порт, НЕ security.Argon2Hasher
	logger *slog.Logger
}

func NewUsersUseCase(repo UserRepository, hasher tenant.PasswordHasher, logger *slog.Logger) *UsersUseCase {
	return &UsersUseCase{repo: repo, hasher: hasher, logger: logger}
}

type CreateUserInput struct {
	Email     string
	Password  string
	FullName  string
	Locale    string
	RoleCodes []string
	ActorID   string
}

func (uc *UsersUseCase) Create(ctx context.Context, in CreateUserInput) (*user.User, error) {
	if in.Email == "" || in.Password == "" {
		return nil, pkgerr.New("email and password are required")
	}

	hash, err := uc.hasher.Hash(in.Password)
	if err != nil {
		return nil, pkgerr.Wrap(err, "hash password")
	}

	u := &user.User{
		Email:        in.Email,
		PasswordHash: hash,
		FullName:     in.FullName,
		Locale:       in.Locale,
		Status:       user.StatusActive,
		CreatedBy:    in.ActorID,
		UpdatedBy:    in.ActorID,
	}
	if err := uc.repo.Create(ctx, u, in.RoleCodes); err != nil {
		return nil, pkgerr.Wrap(err, "create user")
	}

	uc.logger.Info("user created", "email", in.Email, "by", in.ActorID)
	return u, nil
}

func (uc *UsersUseCase) List(ctx context.Context, limit, offset int) ([]*user.User, int, error) {
	return uc.repo.List(ctx, limit, offset)
}

func (uc *UsersUseCase) Deactivate(ctx context.Context, targetID, actorID string) error {
	if targetID == actorID {
		return ErrCannotDeactivateSelf
	}
	if err := uc.repo.UpdateStatus(ctx, targetID, string(user.StatusDisabled), actorID); err != nil {
		return pkgerr.Wrap(err, "deactivate user")
	}
	uc.logger.Info("user deactivated", "id", targetID, "by", actorID)
	return nil
}

func (uc *UsersUseCase) ResetPassword(ctx context.Context, targetID, newPassword, actorID string) error {
	if targetID == actorID {
		return ErrCannotResetOwnPassword
	}
	hash, err := uc.hasher.Hash(newPassword)
	if err != nil {
		return pkgerr.Wrap(err, "hash password")
	}
	if err := uc.repo.ResetPassword(ctx, targetID, hash, actorID); err != nil {
		return pkgerr.Wrap(err, "reset password")
	}
	uc.logger.Info("user password reset", "id", targetID, "by", actorID)
	return nil
}
