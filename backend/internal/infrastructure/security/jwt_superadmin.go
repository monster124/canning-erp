package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// SuperAdminScope — маркер домена токена.
// КРИТИЧНО для изоляции: tenant-Auth отклоняет токены с этим scope,
// SuperAdminAuth отклоняет токены без него.
const SuperAdminScope = "superadmin"

// SuperAdminAccessClaims — claims access-токена Super Admin.
// TenantID отсутствует ПО ДИЗАЙНУ: superadmin работает с Super Admin DB.
type SuperAdminAccessClaims struct {
	jwt.RegisteredClaims
	SuperAdminID uuid.UUID `json:"sid"`
	Scope        string    `json:"scope"` // всегда "superadmin"
	Role         string    `json:"role"`  // admin | superadmin
	TokenType    string    `json:"typ"`
}

// IssueSuperAdminAccessToken — короткоживущий токен (15 мин)
func (m *JWTManager) IssueSuperAdminAccessToken(
	superAdminID uuid.UUID,
	role string,
) (string, error) {
	claims := SuperAdminAccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   superAdminID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(m.accessTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ID:        uuid.NewString(),
		},
		SuperAdminID: superAdminID,
		Scope:        SuperAdminScope,
		Role:         role,
		TokenType:    "access",
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// ValidateSuperAdminAccessToken — подпись + обязательные claims
func (m *JWTManager) ValidateSuperAdminAccessToken(tokenStr string) (*SuperAdminAccessClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &SuperAdminAccessClaims{}, func(t *jwt.Token) (any, error) {
		// Algorithm confusion protection (паритет с tenant-токенами)
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := token.Claims.(*SuperAdminAccessClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token claims")
	}
	if claims.TokenType != "access" {
		return nil, errors.New("wrong token type")
	}
	if claims.Scope != SuperAdminScope {
		return nil, errors.New("token is not a superadmin token")
	}
	if claims.SuperAdminID == uuid.Nil {
		return nil, errors.New("missing super admin id")
	}
	return claims, nil
}