package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"

	"canning-erp/internal/domain/tenant"
	"canning-erp/internal/domain/user"
	"github.com/google/uuid"
)

const (
	maxFailedAttempts = 5
	lockDuration      = 15 * time.Minute
)

type LoginUseCase struct {
	users  *postgres.UserRepository
	hasher security.PasswordHasher
	jwt    *security.JWTManager
	tokens TokenStore          // Работа с refresh_tokens
	audit  AuditLogger
	logger *slog.Logger
}

type LoginResult struct {
	AccessToken  string
	RefreshToken string
	RefreshExp   time.Time
	MustChangePassword bool
	Roles        []string
}

type LoginInput struct {
	Email     string
	Password  string
	IP        net.IP
	UserAgent string
}

type TokenIssuer interface {
	IssueAccessToken(tenantID, userID uuid.UUID, roles []string) (string, error)
	GenerateRefreshToken() (string, time.Time, error)
}

type TokenStore interface {
	StoreRefresh(ctx context.Context, userID uuid.UUID, tokenHash string, exp time.Time) error
	FindRefresh(ctx context.Context, tokenHash string) (userID uuid.UUID, exp time.Time, revoked bool, err error)
	RotateRefresh(ctx context.Context, oldHash, newHash string, exp time.Time) error
}

type AuditLogger interface {
	Write(ctx context.Context, event string, userID *uuid.UUID, email string) error
}

type LoginUseCase struct {
	users  user.Repository
	hasher tenant.PasswordHasher
	jwt    TokenIssuer
	tokens TokenStore
	audit  AuditLogger
	logger *slog.Logger
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// Execute — аутентификация пользователя
func (uc *LoginUseCase) Execute(ctx context.Context, db *sql.DB, in LoginInput) (*LoginResult, error) {
	audit := func(event string, userID *uuid.UUID, details map[string]any) {
		_ = uc.audit.Write(ctx, db, userID, in.Email, event, in.IP, in.UserAgent, details)
	}

	u, err := uc.users.GetByEmail(ctx, db, in.Email)

	// Единое сообщение об ошибке — не раскрываем, существует ли email (anti-enumeration)
	if err != nil {
		// Фиктивный verify для выравнивания времени ответа (anti-timing-attack)
		_ = uc.hasher.Hash(in.Password)
		audit("login_failed", nil, map[string]any{"reason": "user_not_found"})
		return nil, user.ErrInvalidCredentials
	}

	// Проверка блокировок
	switch u.Status {
	case "locked", "disabled":
		audit("login_failed", &u.ID, map[string]any{"reason": "status_" + string(u.Status)})
		return nil, user.ErrAccountDisabled
	}
	if u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
		audit("login_locked", &u.ID, nil)
		return nil, user.ErrAccountLocked
	}

	// Проверка пароля (argon2id)
	if err := uc.hasher.Verify(u.PasswordHash, in.Password); err != nil {
		locked, _ := uc.users.RecordFailedLogin(ctx, db, u.ID, maxFailedAttempts, lockDuration)
		if locked {
			audit("login_locked", &u.ID, map[string]any{"attempts": maxFailedAttempts})
			return nil, user.ErrAccountLocked
		}
		audit("login_failed", &u.ID, nil)
		return nil, user.ErrInvalidCredentials
	}

	// Успех: сброс счётчика неудач
	if err := uc.users.ResetFailedLogins(ctx, db, u.ID); err != nil {
		return nil, fmt.Errorf("reset failed logins: %w", err)
	}

	// Роли + выпуск токенов
	roles, err := uc.users.GetRoles(ctx, db, u.ID)
	if err != nil {
		return nil, fmt.Errorf("load roles: %w", err)
	}

	access, err := uc.jwt.IssueAccessToken(uc.tenantID(ctx), u.ID, roles)
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}

	refresh, refreshExp, err := uc.jwt.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	// Сохраняем SHA-256 хеш refresh-токена (ревокация + ротация)
	if err := uc.tokens.Store(ctx, db, u.ID, hashToken(refresh), refreshExp, in.UserAgent, in.IP); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}

	audit("login_success", &u.ID, nil)
	uc.logger.Info("user logged in", "user_id", u.ID, "email", u.Email)

	return &LoginResult{
		AccessToken:        access,
		RefreshToken:       refresh,
		RefreshExp:         refreshExp,
		MustChangePassword: u.MustChangePassword,
		Roles:              roles,
	}, nil
}
