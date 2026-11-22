package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	authapp "canning-erp/internal/application/auth"
	httperr "canning-erp/internal/interfaces/http"
)

type AuthHandler struct {
	login   *authapp.LoginUseCase
	refresh *authapp.RefreshUseCase
	logger  *slog.Logger
}

func NewAuthHandler(login *authapp.LoginUseCase, refresh *authapp.RefreshUseCase, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{login: login, refresh: refresh, logger: logger}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	result, err := h.login.Execute(r.Context(), req.Email, req.Password)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	result, err := h.refresh.Execute(r.Context(), req.RefreshToken)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
