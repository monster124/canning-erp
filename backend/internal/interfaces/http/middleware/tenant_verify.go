package middleware

import (
	"net/http"

	"canning-erp/internal/domain/tenant"
)

// TenantVerify — после TenantResolver: тенант должен быть active.
// Suspended → 403. Вешать на protectedChain после TenantResolver.
func TenantVerify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := TenantFromContext(r.Context())
		if t == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"tenant not resolved","code":"tenant_missing"}`))
			return
		}
		if t.Status != tenant.StatusActive {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"tenant suspended","code":"tenant_suspended"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
