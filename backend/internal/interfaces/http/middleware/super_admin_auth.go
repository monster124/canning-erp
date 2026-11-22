package middleware

import (
	"context"
	"net/http"
	"strings"

	"canning-erp/internal/infrastructure/security"
	"github.com/google/uuid"
)

type saCtxKey string

const (
	CtxKeySuperAdminID saCtxKey = "super_admin_id"
	CtxKeySuperAdminRole saCtxKey = "super_admin_role"
)

// SuperAdminAuth — валидация superadmin access-токена.
//
// Изоляция доменов (двусторонняя):
//   - здесь: требуется scope == "superadmin" (tenant-токен отклонён)
//   - в tenant Auth: требуется TenantID != Nil (superadmin-токен отклонён)
//
// SuperAdminAuth НЕ использует TenantResolver: роуты /api/admin/*
// работают с Super Admin DB напрямую.
func SuperAdminAuth(jwt *security.JWTManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				writeError(w, http.StatusUnauthorized, "missing bearer token")
				return
			}

			claims, err := jwt.ValidateSuperAdminAccessToken(strings.TrimPrefix(header, "Bearer "))
			if err != nil {
				writeError(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), CtxKeySuperAdminID, claims.SuperAdminID)
			ctx = context.WithValue(ctx, CtxKeySuperAdminRole, claims.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetSuperAdminID — хелпер для хендлеров
func GetSuperAdminID(ctx context.Context) (uuid.UUID, error) {
	id, ok := ctx.Value(CtxKeySuperAdminID).(uuid.UUID)
	if !ok {
		return uuid.Nil, ErrNoSuperAdminInContext
	}
	return id, nil
}