package middleware

import (
	"net/http"

	"canning-erp/internal/domain/user"
)

// RequirePermission — проверка разрешения для защищаемого роута.
// Permissions загружаются из БД тенанта и кэшируются (TTL 60s).
func RequirePermission(perms user.PermissionChecker, code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := GetUserID(r.Context())
			if err != nil {
				writeError(w, http.StatusUnauthorized, "not authenticated")
				return
			}

			allowed, err := perms.HasPermission(r.Context(), userID, code)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "permission check failed")
				return
			}
			if !allowed {
				// Аудит отказа — важен для выявления попыток несанкционированного доступа
				_ = perms.LogDenied(r.Context(), userID, code, r.RemoteAddr)
				writeError(w, http.StatusForbidden, "permission denied: "+code)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// Использование в роутере:
//
//	tenantMux.Handle("POST /api/inventory/issue",
//	    rbac.RequirePermission(permChecker, "inventory.issue")(issueHandler))