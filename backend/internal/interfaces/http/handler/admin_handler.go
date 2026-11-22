package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	adminapp "canning-erp/internal/application/admin"
	"canning-erp/internal/domain/user"
	"canning-erp/internal/interfaces/http/middleware"
	httperr "canning-erp/internal/interfaces/http"
	"github.com/google/uuid"
)

type AdminHandler struct {
	usersUC *adminapp.UsersUseCase
	repo    adminapp.UserRepository
	logger  *slog.Logger
}

func NewAdminHandler(usersUC *adminapp.UsersUseCase, repo adminapp.UserRepository, logger *slog.Logger) *AdminHandler {
	return &AdminHandler{usersUC: usersUC, repo: repo, logger: logger}
}

// ListUsers — GET /api/admin/users?search=&active=&limit=&offset=
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	limit, offset := httperr.ParsePagination(r)

	f := adminapp.UserFilter{Limit: limit, Offset: offset}
	if s := r.URL.Query().Get("search"); s != "" {
		f.Search = s
	}
	if a := r.URL.Query().Get("active"); a != "" {
		active := a == "true"
		f.Active = &active
	}

	users, total, err := h.repo.ListUsers(r.Context(), db, f)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, httperr.PaginatedResponse[*user.User]{
		Data: users, Total: total, Limit: limit, Offset: offset,
	})
}

// CreateUser — POST /api/admin/users
func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var input adminapp.CreateUserInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	u, err := h.usersUC.CreateUser(r.Context(), db, input, createdBy.String())
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	httperr.WriteJSON(w, http.StatusCreated, u)
}

// UpdateUser — PATCH /api/admin/users/{id}
// Поддерживаемые операции: деактивация/активация, смена ролей
func (h *AdminHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	targetID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid user id")
		return
	}

	var req struct {
		Active  *bool       `json:"active"`
		RoleIDs *[]uuid.UUID `json:"role_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	performedBy := middleware.GetUserID(r.Context())

	if req.Active != nil {
		if err := h.usersUC.DeactivateOrActivate(r.Context(), db, targetID, performedBy, *req.Active); err != nil {
			httperr.RespondError(w, r, h.logger, err)
			return
		}
	}

	if req.RoleIDs != nil {
		if err := h.usersUC.SetRoles(r.Context(), db, targetID, *req.RoleIDs, performedBy); err != nil {
			httperr.RespondError(w, r, h.logger, err)
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

// ResetPassword — POST /api/admin/users/{id}/reset-password
// Возвращает временный пароль ОДИН раз — отображается админу для передачи
func (h *AdminHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	targetID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid user id")
		return
	}

	performedBy := middleware.GetUserID(r.Context())
	result, err := h.usersUC.ResetPassword(r.Context(), db, targetID, performedBy)
	if err != nil {
		switch {
		case errors.Is(err, adminapp.ErrCannotResetOwnPassword):
			httperr.WriteError(w, r, http.StatusBadRequest, err.Error())
		default:
			httperr.RespondError(w, r, h.logger, err)
		}
		return
	}

	// no-store: временный пароль не должен попасть в кэш браузера/прокси
	w.Header().Set("Cache-Control", "no-store")
	httperr.WriteJSON(w, http.StatusOK, result)
}

// ListRoles — GET /api/admin/roles
func (h *AdminHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	roles, err := h.repo.ListRoles(r.Context(), db)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, roles)
}

// ListAudit — GET /api/admin/audit?user_id=&event_type=&date_from=&date_to=&limit=&offset=
func (h *AdminHandler) ListAudit(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	limit, offset := httperr.ParsePagination(r)

	f := adminapp.AuditFilter{Limit: limit, Offset: offset}

	if uid := r.URL.Query().Get("user_id"); uid != "" {
		id, err := uuid.Parse(uid)
		if err != nil {
			httperr.WriteError(w, r, http.StatusBadRequest, "invalid user_id")
			return
		}
		f.UserID = &id
	}
	if et := r.URL.Query().Get("event_type"); et != "" {
		f.EventType = et
	}
	if df := r.URL.Query().Get("date_from"); df != "" {
		if t, err := time.Parse(time.RFC3339, df); err == nil {
			f.DateFrom = &t
		}
	}
	if dt := r.URL.Query().Get("date_to"); dt != "" {
		if t, err := time.Parse(time.RFC3339, dt); err == nil {
			f.DateTo = &t
		}
	}

	entries, total, err := h.repo.ListAuthAudit(r.Context(), db, f)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, httperr.PaginatedResponse[adminapp.AuditEntry]{
		Data: entries, Total: total, Limit: limit, Offset: offset,
	})
}