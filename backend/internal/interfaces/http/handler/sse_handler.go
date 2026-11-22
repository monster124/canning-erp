package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"canning-erp/internal/infrastructure/realtime"
	"canning-erp/internal/interfaces/http/middleware"
)

type SSEHandler struct {
	tickets realtime.TicketStore
}

func NewSSEHandler(tickets realtime.TicketStore) *SSEHandler {
	return &SSEHandler{tickets: tickets}
}

// IssueTicket — POST /api/sse/ticket
// Требует обычный tenant-Auth (Bearer). Ответ: одноразовый ticket, TTL 30 сек.
func (h *SSEHandler) IssueTicket(w http.ResponseWriter, r *http.Request) {
	userID, err := middleware.GetUserID(r.Context())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	tenantID, err := middleware.GetTenantID(r.Context())
	if err != nil {
		writeError(w, http.StatusForbidden, "tenant not resolved")
		return
	}

	ticket, err := h.tickets.Issue(userID, tenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // ticket не должен кэшироваться
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ticket":     ticket,
		"expires_in": 30,
		"issued_at":  time.Now().UTC().Format(time.RFC3339),
	})
}