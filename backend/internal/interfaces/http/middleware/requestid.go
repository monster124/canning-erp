package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type reqIDKey string

const CtxKeyRequestID reqIDKey = "request_id"

// RequestID — генерирует ID запроса для корреляции логов и ответов.
// Клиент может сообщить X-Request-ID при инциденте — поддержка
// находит запись в логах за секунды.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), CtxKeyRequestID, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func GetRequestID(ctx context.Context) string {
	if v, ok := ctx.Value(CtxKeyRequestID).(string); ok {
		return v
	}
	return ""
}