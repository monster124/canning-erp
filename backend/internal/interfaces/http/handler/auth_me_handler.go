package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"canning-erp/internal/interfaces/http/middleware"
	httperr "canning-erp/internal/interfaces/http"
)

// ================================================================
// GET /api/auth/me — текущий пользователь + roles + permissions.
//
// Вызывается после login и при каждом старте приложения (hydration
// auth-store). Ответ кэшируется 60 сек (in-memory, per-tenant).
//
// Кэш-ключ: tenantID + userID. Permissions меняются редко;
// инвалидация — TTL (60с) + logout (очистка невозможна для
// shared-кэша между репликами — TTL компромисс, задокументирован).
// ================================================================

type MeResponse struct {
	ID          string   `json:"id"`
	Email       string   `json:"email"`
	FullName    string   `json:"full_name"`
	Locale      string   `json:"locale"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

type meCacheEntry struct {
	resp       *MeResponse
	expiresAt  time.Time
}

type MeHandler struct {
	mu    sync.Mutex
	cache map[string]*meCacheEntry
	ttl   time.Duration
}

func NewMeHandler() *MeHandler {
	return &MeHandler{
		cache: make(map[string]*meCacheEntry),
		ttl:   60 * time.Second,
	}
}

func (h *MeHandler) Me(w http.ResponseWriter, r *http.Request) {
	db, err := middleware.GetTenantDB(r.Context())
	if err != nil {
		httperr.WriteError(w, r, http.StatusInternalServerError, "tenant db unavailable")
		return
	}

	userID, err := middleware.GetUserID(r.Context())
	if err != nil {
		httperr.WriteError(w, r, http.StatusUnauthorized, "not authenticated")
		return
	}
	tenantID, _ := middleware.GetTenantID(r.Context())

	// ── Кэш ──
	cacheKey := tenantID.String() + ":" + userID.String()
	h.mu.Lock()
	if e, ok := h.cache[cacheKey]; ok && time.Now().Before(e.expiresAt) {
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, max-age=30") // клиентский кэш < серверного
		_ = json.NewEncoder(w).Encode(e.resp)
		return
	}
	h.mu.Unlock()

	// ── Загрузка ──
	resp, err := h.load(r.Context(), db, userID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	// ── Fill кэша ──
	h.mu.Lock()
	h.cache[cacheKey] = &meCacheEntry{resp: resp, expiresAt: time.Now().Add(h.ttl)}
	// Простая защита от роста: > 10000 записей → полная очистка
	if len(h.cache) > 10000 {
		h.cache = make(map[string]*meCacheEntry)
	}
	h.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, max-age=30")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *MeHandler) load(ctx context.Context, db *sql.DB, userID uuid.UUID) (*MeResponse, error) {
	resp := &MeResponse{
		ID:          userID.String(),
		Roles:       []string{},
		Permissions: []string{},
	}

	err := db.QueryRowContext(ctx, `
		SELECT email, full_name, locale, status FROM users WHERE id = $1
	`, userID).Scan(&resp.Email, &resp.FullName, &resp.Locale, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, user.ErrNotFound
		}
		return nil, fmt.Errorf("load user: %w", err)
	}

	if status != "active" {
		return nil, user.ErrAccountDisabled
	}

	// Roles (действующие, с учётом valid_from/valid_to)
	rows, err := db.QueryContext(ctx, `
		SELECT r.code
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1
		  AND ur.valid_from <= now()
		  AND (ur.valid_to IS NULL OR ur.valid_to > now())
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("load roles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err == nil {
			resp.Roles = append(resp.Roles, code)
		}
	}

	// Permissions (агрегированные по ролям)
	prows, err := db.QueryContext(ctx, `
		SELECT DISTINCT p.code
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1
		  AND ur.valid_from <= now()
		  AND (ur.valid_to IS NULL OR ur.valid_to > now())
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("load permissions: %w", err)
	}
	defer prows.Close()
	for prows.Next() {
		var code string
		if err := prows.Scan(&code); err == nil {
			resp.Permissions = append(resp.Permissions, code)
		}
	}

	return resp, nil
}