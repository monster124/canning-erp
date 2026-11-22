package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
)

// Recover — ловит panic, пишет stack в лог с request_id, клиенту — generic 500.
// В цепочке сразу после RequestID.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				logger.Error("panic recovered",
					"panic", rec,
					"request_id", GetRequestID(r.Context()),
					"method", r.Method,
					"path", r.URL.Path,
					"stack", string(debug.Stack()),
				)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"internal error","code":"panic"}`))
			}()
			next.ServeHTTP(w, r)
		})
	}
}
