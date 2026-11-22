package middleware

import (
	"net/http"
	"strings"
)

// CSPMiddleware — Content-Security-Policy header
//
// Защита от XSS:
//   - default-src 'self' — только свой домен
//   - script-src 'self' — никаких inline-скриптов (кроме nonce)
//   - style-src 'self' 'unsafe-inline' — Tailwind требует inline styles
//   - img-src 'self' data: blob: — для камерных потоков и data URI
//   - connect-src 'self' — API + SSE
//   - media-src 'self' blob: — для камеры (html5-qrcode)
//   - frame-ancestors 'none' — защита от clickjacking
func CSPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		csp := strings.Join([]string{
			"default-src 'self'",
			"script-src 'self'",
			"style-src 'self' 'unsafe-inline'",
			"img-src 'self' data: blob:",
			"font-src 'self' data:",
			"connect-src 'self'",
			"media-src 'self' blob:",
			"frame-ancestors 'none'",
			"base-uri 'self'",
			"form-action 'self'",
		}, "; ")

		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(self), geolocation=(), microphone=()")

		next.ServeHTTP(w, r)
	})
}