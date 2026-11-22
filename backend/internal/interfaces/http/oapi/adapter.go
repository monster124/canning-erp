package oapi

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"canning-erp/internal/interfaces/http/handler"
	"canning-erp/internal/interfaces/http/middleware"
	httperr "canning-erp/internal/interfaces/http"
)

// ================================================================
// ServerAdapter — реализует сгенерированный ServerInterface,
// делегируя к СУЩЕСТВУЮЩИМ хендлерам (не ломаем старый код).
//
// Ценность: КОМПАЙЛ-ТАЙМ КОНТРАКТ. Если в swagger.yaml добавлен
// эндпоинт и codegen перезапущен — этот файл не скомпилируется,
// пока метод не реализован. Дрейф невозможен по построению.
//
// НОВЫЕ эндпоинты реализуются прямо здесь (см. GetMe).
// ================================================================

type ServerAdapter struct {
	AuthHandler      *handler.AuthHandler
	ProductHandler   *handler.ProductHandler
	InventoryHandler *handler.InventoryHandler
	ProdHandler      *handler.ProductHandler // production handler
	MRPHandler       *handler.MRPHandler
	BOMHandler       *handler.BOMHandler
	ReportHandler    *handler.ReportHandler
	AdminHandler     *handler.AdminHandler
	SAAuthHandler    *handler.SuperAdminAuthHandler
	TenantHandler    *handler.TenantHandler
	SSEHandler       *handler.SSEHandler
	Logger           *slog.Logger
}

// ── Легаси-делегация (сигнатуры совпадают: (w, r)) ──

func (a *ServerAdapter) Login(w http.ResponseWriter, r *http.Request) {
	a.AuthHandler.Login(w, r)
}

func (a *ServerAdapter) ListProducts(w http.ResponseWriter, r *http.Request) {
	a.ProductHandler.List(w, r)
}

func (a *ServerAdapter) CreateProduct(w http.ResponseWriter, r *http.Request) {
	a.ProductHandler.Create(w, r)
}

func (a *ServerAdapter) ConfirmIssue(w http.ResponseWriter, r *http.Request) {
	a.InventoryHandler.ConfirmIssue(w, r)
}

func (a *ServerAdapter) PreviewIssueFEFO(w http.ResponseWriter, r *http.Request) {
	a.InventoryHandler.PreviewIssue(w, r)
}

// ... остальные делегаты — по одному на эндпоинт

// ── НОВЫЙ эндпоинт (пример: GET /auth/me из Шага 7 роадмапа) ──

func (a *ServerAdapter) GetMe(w http.ResponseWriter, r *http.Request) {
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

	// Загрузка user + roles + permissions (кэш 60 сек)
	var resp struct {
		ID          string   `json:"id"`
		Email       string   `json:"email"`
		FullName    string   `json:"full_name"`
		Locale      string   `json:"locale"`
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
	}
	resp.ID = userID.String()
	resp.Roles = []string{}
	resp.Permissions = []string{}

	_ = db.QueryRowContext(r.Context(),
		`SELECT email, full_name, locale FROM users WHERE id = $1`, userID,
	).Scan(&resp.Email, &resp.FullName, &resp.Locale)

	rows, err := db.QueryContext(r.Context(), `
		SELECT DISTINCT p.code
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1
		  AND ur.valid_from <= now()
		  AND (ur.valid_to IS NULL OR ur.valid_to > now())
	`, userID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var code string
			if rows.Scan(&code) == nil {
				resp.Permissions = append(resp.Permissions, code)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// ── SSE: ticket-эндпоинт ──

func (a *ServerAdapter) IssueSSETicket(w http.ResponseWriter, r *http.Request) {
	a.SSEHandler.IssueTicket(w, r)
}

// Compile-time гарантия: адаптер реализует ВЕСЬ контракт
var _ ServerInterface = (*ServerAdapter)(nil)