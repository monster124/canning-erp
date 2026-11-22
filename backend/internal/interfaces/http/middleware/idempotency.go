package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"time"

	"canning-erp/internal/domain/idempotency"
	"github.com/google/uuid"
)

const (
	HeaderIdempotencyKey = "Idempotency-Key"

	// maxCachedBody — лимит кэширования тела ответа.
	// Больше — кэшируется только статус (реплей вернёт статус без тела).
	maxCachedBody = 64 * 1024

	// inFlightWaitTimeout — bounded-ожидание для параллельных дублей
	// (double-tap: второй запрос ждёт завершения первого и получает
	// тот же ответ вместо 409).
	inFlightWaitTimeout = 3 * time.Second
)

// Idempotency — обёртка мутационных эндпоинтов.
//
// Требует в контексте: *sql.DB (TenantResolver), tenantID (TenantResolver).
// userID — опционально (аудит; при отсутствии — "unknown").
//
// Семантика:
//   - нет ключа + required → 400
//   - ключ не UUID → 400
//   - ключ завершён + hash совпадает → реплей оригинального статуса
//     (не обязательно 200: create возвращает 201) + X-Idempotent-Replay: true
//   - ключ завершён + hash НЕ совпадает → 422 (клиентский баг: ключ
//     переиспользован с другим payload)
//   - ключ in-flight → bounded-wait → реплей или 409 + Retry-After
//   - хендлер ≥ 500 → Release (ретрай разрешён)
//   - хендлер 4xx → ответ кэшируется (ошибка клиента детерминирована)
func Idempotency(store idempotency.Store, required bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			keyStr := r.Header.Get(HeaderIdempotencyKey)
			if keyStr == "" {
				if required {
					writeError(w, http.StatusBadRequest,
						"Idempotency-Key header is required for this endpoint")
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			key, err := uuid.Parse(keyStr)
			if err != nil {
				writeError(w, http.StatusBadRequest, "Idempotency-Key must be a UUID")
				return
			}

			db, err := GetTenantDB(r.Context())
			if err != nil {
				writeError(w, http.StatusInternalServerError, "tenant db unavailable")
				return
			}
			tenantID, err := GetTenantID(r.Context())
			if err != nil {
				writeError(w, http.StatusForbidden, "tenant not resolved")
				return
			}
			createdBy := "unknown"
			if userID, err := GetUserID(r.Context()); err == nil {
				createdBy = userID.String()
			}

			// request_hash = SHA-256(method + path + body).
			// Тело читается и ВОССТАНАВЛИВАЕТСЯ для хендлера.
			var body []byte
			if r.Body != nil {
				body, err = io.ReadAll(r.Body)
				if err != nil {
					writeError(w, http.StatusBadRequest, "cannot read request body")
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			requestHash := hashRequest(r.Method, r.URL.Path, body)
			endpoint := r.Method + " " + r.URL.Path

			// ── Acquire ──
			resp, err := store.TryAcquire(r.Context(), db, key, tenantID, endpoint, requestHash, createdBy)
			if err != nil {
				if !errors.Is(err, idempotency.ErrInFlight) {
					writeError(w, http.StatusInternalServerError, "internal error")
					return
				}
				// In-flight: bounded-ожидание (double-tap)
				resp, err = store.WaitForCompletion(r.Context(), db, key, tenantID, inFlightWaitTimeout)
				if err != nil {
					w.Header().Set("Retry-After", "5")
					writeError(w, http.StatusConflict,
						"request with this idempotency key is already being processed")
					return
				}
			}

			// ── Replay ──
			if resp != nil {
				if resp.RequestHash != requestHash {
					writeError(w, http.StatusUnprocessableEntity,
						"idempotency key was already used with a different request payload")
					return
				}
				w.Header().Set("X-Idempotent-Replay", "true")
				if resp.Body != nil {
					w.Header().Set("Content-Type", "application/json")
				}
				w.WriteHeader(resp.Status)
				if resp.Body != nil {
					_, _ = w.Write(resp.Body)
				}
				return
			}

			// ── Owner: выполнение с захватом ответа ──
			rec := &idemCapture{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if !rec.wroteHeader {
				rec.status = http.StatusOK
			}

			if rec.status >= 500 {
				// Серверная ошибка — ключ освобождается, ретрай разрешён
				_ = store.Release(r.Context(), db, key, tenantID)
			} else {
				var bodyToCache []byte
				if !rec.overflow {
					bodyToCache = rec.buf.Bytes()
				}
				_ = store.Complete(r.Context(), db, key, tenantID, rec.status, bodyToCache)
			}
		})
	}
}

func hashRequest(method, path string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(method))
	h.Write([]byte{0})
	h.Write([]byte(path))
	h.Write([]byte{0})
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// idemCapture — passthrough-писатель с буферизацией (до maxCachedBody)
type idemCapture struct {
	http.ResponseWriter
	buf         bytes.Buffer
	status      int
	wroteHeader bool
	overflow    bool
}

func (c *idemCapture) WriteHeader(code int) {
	if !c.wroteHeader {
		c.status = code
		c.wroteHeader = true
	}
	c.ResponseWriter.WriteHeader(code)
}

func (c *idemCapture) Write(b []byte) (int, error) {
	if !c.wroteHeader {
		c.WriteHeader(http.StatusOK)
	}
	if !c.overflow {
		if c.buf.Len()+len(b) > maxCachedBody {
			c.overflow = true // тело не кэшируем, но passthrough продолжается
		} else {
			c.buf.Write(b)
		}
	}
	return c.ResponseWriter.Write(b)
}

func (c *idemCapture) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}