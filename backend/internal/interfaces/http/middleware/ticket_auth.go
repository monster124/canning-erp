package middleware

import (
	"context"
	"net/http"

	"canning-erp/internal/infrastructure/realtime"
)

// TicketAuth — авторизация SSE-соединения по одноразовому ticket.
// Заменяет Auth middleware на GET /api/sse (EventSource не умеет заголовки).
// Кладёт tenant_id + user_id в контекст — SSEHub.ServeSSE читает их оттуда.
func TicketAuth(store realtime.TicketStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ticket := r.URL.Query().Get("ticket")
			if ticket == "" {
				writeError(w, http.StatusUnauthorized, "missing sse ticket")
				return
			}

			info, err := store.Redeem(ticket)
			if err != nil {
				// Единый ответ — не раскрываем, истёк или не существовал
				writeError(w, http.StatusUnauthorized, "invalid or expired sse ticket")
				return
			}

			ctx := context.WithValue(r.Context(), CtxKeyTenantID, info.TenantID)
			ctx = context.WithValue(ctx, CtxKeyUserID, info.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}