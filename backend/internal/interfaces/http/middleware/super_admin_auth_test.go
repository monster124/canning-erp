package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"canning-erp/internal/infrastructure/security"
	"github.com/google/uuid"
)

func TestSuperAdminAuth(t *testing.T) {
	jwtManager := security.NewJWTManager("test-secret", 15*time.Minute, 7*24*time.Hour)
	saID := uuid.New()

	handler := SuperAdminAuth(jwtManager)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := GetSuperAdminID(r.Context())
		if err != nil || id != saID {
			t.Errorf("super admin id in ctx: got %v, err=%v", id, err)
		}
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("valid_superadmin_token_passes", func(t *testing.T) {
		token, err := jwtManager.IssueSuperAdminAccessToken(saID, "superadmin")
		if err != nil {
			t.Fatalf("issue: %v", err)
		}
		req := httptest.NewRequest("POST", "/api/admin/tenants", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("tenant_token_rejected_no_scope", func(t *testing.T) {
		// Tenant-токен: есть tid, НЕТ scope → SuperAdminAuth обязан отклонить
		tenantToken, _ := jwtManager.IssueAccessToken(uuid.New(), saID, []string{"admin"})
		req := httptest.NewRequest("POST", "/api/admin/tenants", nil)
		req.Header.Set("Authorization", "Bearer "+tenantToken)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("tenant token must be rejected, got %d", rec.Code)
		}
	})

	t.Run("missing_bearer_rejected", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/admin/tenants", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("garbage_token_rejected", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/admin/tenants", nil)
		req.Header.Set("Authorization", "Bearer not-a-jwt")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})
}