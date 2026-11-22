// internal/interfaces/http/handler/super_admin_auth_handler.go
package handler

import (
	"encoding/json"
	"net/http"
	"time"

	tenantApp "canning-erp/internal/application/tenant"
	"canning-erp/internal/interfaces/http/middleware"
)

type SuperAdminAuthHandler struct {
	loginUC *tenantApp.SuperAdminAuthUseCase
	csrfProtector *middleware.CSRFProtector
}

func NewSuperAdminAuthHandler(loginUC *tenantApp.SuperAdminAuthUseCase, csrfProtector *middleware.CSRFProtector) *SuperAdminAuthHandler {
	return &SuperAdminAuthHandler{loginUC: loginUC, csrf: csrf}
}

// Login — POST /api/admin/auth/login
func (h *SuperAdminAuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.loginUC.Login(r.Context(), h.superAdminDB(r), tenantApp.SuperAdminLoginInput{
		Email:     req.Email,
		Password:  req.Password,
		IP:        clientIP(r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	// Refresh — httpOnly cookie (паритет с tenant-flow)
	http.SetCookie(w, &http.Cookie{
		Name:     "sa_refresh_token",
		Value:    result.RefreshToken,
		Path:     "/api/admin/auth",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(time.Until(result.RefreshExp).Seconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": result.AccessToken,
		"role":         result.Role,
	})
}

// Refresh — POST /api/admin/auth/refresh (CSRF-защищён, cookie)
func (h *SuperAdminAuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("sa_refresh_token")
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "missing refresh token")
		return
	}

	result, err := h.loginUC.Refresh(r.Context(), h.superAdminDB(r), cookie.Value)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name: "sa_refresh_token", Value: result.RefreshToken,
		Path: "/api/admin/auth", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(time.Until(result.RefreshExp).Seconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": result.AccessToken,
		"role":         result.Role,
	})
}

// Logout — POST /api/admin/auth/logout
func (h *SuperAdminAuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("sa_refresh_token"); err == nil {
		_ = h.loginUC.Logout(r.Context(), h.superAdminDB(r), cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: "sa_refresh_token", Value: "", Path: "/api/admin/auth",
		MaxAge: -1,
	})
	w.WriteHeader(http.StatusNoContent)
}