package tenant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"canning-erp/internal/domain/tenant"
	"github.com/google/uuid"
)

const (
	saMaxFailedAttempts = 5
	saLockDuration      = 15 * time.Minute
	saRefreshTTL        = 12 * time.Hour
)

// SuperAdminTokenIssuer — порт JWT. Реализация: infrastructure/security.
// Объявлен здесь, чтобы application не импортировал security.
type SuperAdminTokenIssuer interface {
	IssueSuperAdminAccessToken(userID uuid.UUID, role string) (string, error)
}

type SuperAdminAuthUseCase struct {
	repo   tenant.SuperAdminAuthRepository
	hasher tenant.PasswordHasher
	jwt    SuperAdminTokenIssuer
	logger *slog.Logger
}

func NewSuperAdminAuthUseCase(
	repo tenant.SuperAdminAuthRepository,
	hasher tenant.PasswordHasher,
	jwt SuperAdminTokenIssuer,
	logger *slog.Logger,
) *SuperAdminAuthUseCase {
	return &SuperAdminAuthUseCase{
		repo:   repo,
		hasher: hasher,
		jwt:    jwt,
		logger: logger,
	}
}

type SuperAdminLoginResult struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	RefreshExp   time.Time `json:"refresh_exp"`
	Role         string    `json:"role"`
}

type SuperAdminLoginInput struct {
	Email     string
	Password  string
	IP        string
	UserAgent string
}

func (uc *SuperAdminAuthUseCase) Login(
	ctx context.Context, db *sql.DB, in SuperAdminLoginInput,
) (*SuperAdminLoginResult, error) {

	audit := func(event string, id *uuid.UUID, details map[string]any) {
		_ = uc.repo.WriteAuthAudit(ctx, db, id, in.Email, event, in.IP, in.UserAgent, details)
	}

	u, err := uc.repo.GetSuperAdminByEmail(ctx, db, in.Email)
	if err != nil {
		_, _ = uc.hasher.Hash(in.Password) // anti-timing
		audit("login_failed", nil, map[string]any{"reason": "user_not_found"})
		return nil, tenant.ErrSuperAdminInvalidCreds
	}

	if !u.IsActive {
		audit("login_failed", &u.ID, map[string]any{"reason": "disabled"})
		return nil, tenant.ErrSuperAdminDisabled
	}
	if u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
		audit("login_locked", &u.ID, nil)
		return nil, tenant.ErrSuperAdminLocked
	}

	ok, err := uc.hasher.Verify(u.PasswordHash, in.Password)
	if err != nil || !ok {
		locked, _ := uc.repo.RecordFailedLogin(ctx, db, u.ID, saMaxFailedAttempts, saLockDuration)
		if locked {
			audit("login_locked", &u.ID, map[string]any{"attempts": saMaxFailedAttempts})
			return nil, tenant.ErrSuperAdminLocked
		}
		audit("login_failed", &u.ID, nil)
		return nil, tenant.ErrSuperAdminInvalidCreds
	}

	if err := uc.repo.ResetFailedLogins(ctx, db, u.ID); err != nil {
		return nil, fmt.Errorf("reset failed logins: %w", err)
	}

	access, err := uc.jwt.IssueSuperAdminAccessToken(u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}

	refreshRaw, refreshExp, err := generateSARawToken()
	if err != nil {
		return nil, err
	}

	if err := uc.repo.StoreRefreshToken(ctx, db, &tenant.SuperAdminRefreshToken{
		ID:           uuid.New(),
		SuperAdminID: u.ID,
		TokenHash:    hashToken(refreshRaw),
		DeviceInfo:   in.UserAgent,
		ExpiresAt:    refreshExp,
	}, in.IP); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}

	audit("login_success", &u.ID, nil)
	uc.logger.Info("super admin logged in", "super_admin_id", u.ID, "email", u.Email)

	return &SuperAdminLoginResult{
		AccessToken:  access,
		RefreshToken: refreshRaw,
		RefreshExp:   refreshExp,
		Role:         u.Role,
	}, nil
}

func (uc *SuperAdminAuthUseCase) Refresh(
	ctx context.Context, db *sql.DB, rawRefreshToken string,
) (*SuperAdminLoginResult, error) {

	stored, err := uc.repo.FindValidRefreshToken(ctx, db, hashToken(rawRefreshToken))
	if err != nil {
		return nil, tenant.ErrSuperAdminRefreshInvalid
	}

	if stored.RevokedAt != nil {
		_ = uc.repo.RevokeAllForSuperAdmin(ctx, db, stored.SuperAdminID)
		_ = uc.repo.WriteAuthAudit(ctx, db, &stored.SuperAdminID, "",
			"token_replay_detected", "", "", nil)
		uc.logger.Warn("superadmin refresh token replay detected",
			"super_admin_id", stored.SuperAdminID)
		return nil, errors.New("refresh token reuse detected, all sessions revoked")
	}

	if stored.ExpiresAt.Before(time.Now()) {
		return nil, tenant.ErrSuperAdminRefreshInvalid
	}

	var role string
	var isActive bool
	err = db.QueryRowContext(ctx,
		`SELECT role, is_active FROM super_admin_users WHERE id = $1`,
		stored.SuperAdminID).Scan(&role, &isActive)
	if err != nil || !isActive {
		_ = uc.repo.RevokeAllForSuperAdmin(ctx, db, stored.SuperAdminID)
		return nil, tenant.ErrSuperAdminRefreshInvalid
	}

	access, err := uc.jwt.IssueSuperAdminAccessToken(stored.SuperAdminID, role)
	if err != nil {
		return nil, err
	}

	newRaw, newExp, err := generateSARawToken()
	if err != nil {
		return nil, err
	}

	if err := uc.repo.RotateRefreshToken(ctx, db, stored.ID, &tenant.SuperAdminRefreshToken{
		ID:           uuid.New(),
		SuperAdminID: stored.SuperAdminID,
		TokenHash:    hashToken(newRaw),
		DeviceInfo:   stored.DeviceInfo,
		ExpiresAt:    newExp,
	}); err != nil {
		return nil, fmt.Errorf("rotate refresh token: %w", err)
	}

	_ = uc.repo.WriteAuthAudit(ctx, db, &stored.SuperAdminID, "",
		"token_refreshed", "", "", nil)

	return &SuperAdminLoginResult{
		AccessToken:  access,
		RefreshToken: newRaw,
		RefreshExp:   newExp,
		Role:         role,
	}, nil
}

func (uc *SuperAdminAuthUseCase) Logout(ctx context.Context, db *sql.DB, rawRefreshToken string) error {
	stored, err := uc.repo.FindValidRefreshToken(ctx, db, hashToken(rawRefreshToken))
	if err != nil {
		return nil
	}
	_, err = db.ExecContext(ctx, `
		UPDATE super_admin_refresh_tokens SET revoked_at = now() WHERE id = $1
	`, stored.ID)
	return err
}

func generateSARawToken() (string, time.Time, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), time.Now().Add(saRefreshTTL), nil
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}
