package security

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// AccessClaims — claims access-токена
// TenantID вшит в токен — пользователь не может "переключить" тенант,
// подделав заголовок Host: токен подписан с привязкой к конкретному тенанту.
type AccessClaims struct {
	jwt.RegisteredClaims
	TenantID    uuid.UUID `json:"tid"`
	UserID      uuid.UUID `json:"uid"`
	RoleCodes   []string  `json:"roles"`
	TokenType   string    `json:"typ"` // "access"
}

type JWTManager struct {
	secret        []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	issuer        string
}

func NewJWTManager(secret string, accessTTL, refreshTTL time.Duration) *JWTManager {
	return &JWTManager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		issuer:     "canning-erp",
	}
}

// IssueAccessToken — генерирует access-токен (короткоживущий, 15 мин)
func (m *JWTManager) IssueAccessToken(tenantID, userID uuid.UUID, roles []string) (string, error) {
	claims := AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.accessTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ID:        uuid.NewString(),
		},
		TenantID:  tenantID,
		UserID:    userID,
		RoleCodes: roles,
		TokenType: "access",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// GenerateRefreshToken — CSPRNG refresh-токен (256 бит энтропии)
// Хранится на сервере в виде SHA-256 хеша; клиенту отдаётся в httpOnly cookie
func (m *JWTManager) GenerateRefreshToken() (string, time.Time, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, fmt.Errorf("refresh token entropy: %w", err)
	}
	exp := time.Now().Add(m.refreshTTL)
	if m.refreshTTL <= 0 {
		exp = time.Now().Add(30 * 24 * time.Hour)
	}
	return base64.RawURLEncoding.EncodeToString(b), exp, nil
}

func newRefreshToken() (string, time.Time, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, fmt.Errorf("refresh token entropy: %w", err)
	}
	exp := time.Now().Add(30 * 24 * time.Hour)
	return base64.RawURLEncoding.EncodeToString(b), exp, nil
}

// ValidateAccessToken — проверка подписи и claims
func (m *JWTManager) ValidateAccessToken(tokenStr string) (*AccessClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AccessClaims{}, func(t *jwt.Token) (any, error) {
		// Защита от algorithm confusion attack
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := token.Claims.(*AccessClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token claims")
	}
	if claims.TokenType != "access" {
		return nil, errors.New("wrong token type")
	}
	return claims, nil
}
