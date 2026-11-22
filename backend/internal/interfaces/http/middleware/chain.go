// internal/interfaces/http/middleware/chain.go
package middleware

import "net/http"

// Chain — объединяет несколько middleware в один
func Chain(middlewares ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(final http.Handler) http.Handler {
		for i := len(middlewares) - 1; i >= 0; i-- {
			final = middlewares[i](final)
		}
		return final
	}
}