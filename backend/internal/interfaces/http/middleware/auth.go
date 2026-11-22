package middleware

import (
	"net/http"
	"strings"

	"canning-erp/internal/infrastructure/security"
)

type AuthMiddleware struct {
	jwt *security.JWTManager
}

// Auth — валидация access-токена из заголовка Authorization: Bearer <token>
func (m *AuthMiddleware) Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		
		claims, err := m.jwt.ValidateAccessToken(strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}

		// ⚠️ Изоляция доменов: superadmin-токен не содержит tid (uuid.Nil)
		// и не может использоваться в tenant-контексте.
		if claims.TenantID == uuid.Nil {
			writeError(w, http.StatusForbidden, "token tenant mismatch")
			return
		}

		claims, err := m.jwt.ValidateAccessToken(strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}

		// Защита от token/tenant mismatch:
		// TenantID в токене обязан совпадать с тенантом из TenantResolver
		resolvedTenant, err := GetTenantID(r.Context())
		if err != nil || resolvedTenant != claims.TenantID {
			writeError(w, http.StatusForbidden, "token tenant mismatch")
			return
		}

		ctx := WithUserID(r.Context(), claims.UserID)
		ctx = WithRoles(ctx, claims.RoleCodes)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}