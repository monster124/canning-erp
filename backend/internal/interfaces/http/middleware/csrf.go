package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
)

const (
	csrfCookieName = "erp_csrf"
	csrfHeaderName = "X-CSRF-Token"
)

// CSRFProtector — double-submit: cookie erp_csrf (не httpOnly, читает JS)
// + заголовок X-CSRF-Token. Verify на refresh/logout (state-changing cookie-auth).
type CSRFProtector struct{}

func NewCSRFProtector() *CSRFProtector { return &CSRFProtector{} }

// Issue ставит CSRF-cookie (вызывать из login-хендлера после успеха).
func (p *CSRFProtector) Issue(w http.ResponseWriter) string {
	token := newCSRFToken()
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 30,
		SameSite: http.SameSiteLaxMode,
		Secure:   false, // true в prod за TLS
		HttpOnly: false,
	})
	return token
}

// Verify сравнивает cookie и заголовок. Несовпадение → 403.
func (p *CSRFProtector) Verify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(csrfCookieName)
		header := r.Header.Get(csrfHeaderName)
		if err != nil || c.Value == "" || header == "" ||
			subtle.ConstantTimeCompare([]byte(c.Value), []byte(header)) != 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"csrf token mismatch","code":"csrf"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
