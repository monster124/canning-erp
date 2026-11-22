package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"canning-erp/internal/infrastructure/security"
)

// Refresh — ротация refresh-токена с обнаружением replay-атаки
func (uc *LoginUseCase) Refresh(ctx context.Context, db *sql.DB, rawRefreshToken string) (*LoginResult, error) {
	tokenHash := hashToken(rawRefreshToken)

	stored, err := uc.tokens.FindValid(ctx, db, tokenHash)
	if err != nil {
		return nil, errors.New("invalid refresh token")
	}

	// Revoked-токен в обращении = возможна replay-атака → ревокация ВСЕЙ цепочки пользователя
	if stored.RevokedAt != nil {
		_ = uc.tokens.RevokeAllForUser(ctx, db, stored.UserID)
		_ = uc.audit.Write(ctx, db, &stored.UserID, "", "token_replay_detected", nil, "", nil)
		return nil, errors.New("refresh token reuse detected, all sessions revoked")
	}

	// Истёкший
	if stored.IsExpired() {
		return nil, errors.New("refresh token expired")
	}

	// Ротация: старый → revoked, ссылка на новый
	roles, err := uc.users.GetRoles(ctx, db, stored.UserID)
	if err != nil {
		return nil, err
	}

	access, err := uc.jwt.IssueAccessToken(uc.tenantID(ctx), stored.UserID, roles)
	if err != nil {
		return nil, err
	}

	newRaw, newExp, err := uc.jwt.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}

	if err := uc.tokens.Rotate(ctx, db, stored.ID, stored.UserID, hashToken(newRaw), newExp); err != nil {
		return nil, fmt.Errorf("rotate token: %w", err)
	}

	return &LoginResult{
		AccessToken:  access,
		RefreshToken: newRaw,
		RefreshExp:   newExp,
		Roles:        roles,
	}, nil
}

// Logout — отзыв конкретного refresh-токена
func (uc *LoginUseCase) Logout(ctx context.Context, db *sql.DB, rawRefreshToken string) error {
	return uc.tokens.Revoke(ctx, db, hashToken(rawRefreshToken))
}