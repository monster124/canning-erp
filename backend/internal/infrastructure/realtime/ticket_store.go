package realtime

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ================================================================
// TicketStore — одноразовые short-lived tickets для SSE.
//
// Угроза: EventSource не поддерживает Authorization header →
// access token в query string попадает в access.log/referer.
//
// Решение: POST /api/sse/ticket (с Bearer) → одноразовый ticket
// (TTL 30 сек) → GET /api/sse?ticket=... → Redeem (валидация +
// удаление атомарно под lock) → соединение живёт без токена.
//
// Хранение: SHA-256(ticket) — при дампе памяти угнать ticket нельзя.
//
// ⚠️ MULTI-REPLICA: in-memory store требует, чтобы ticket-выдача и
// EventSource попали на ОДНУ реплику. Для K8s (3 реплики) замените
// реализацию на Redis (интерфейс TicketStore это позволяет) или
// включите sticky sessions на ingress. In-memory — корректен для
// single-replica dev/staging.
// ================================================================

var (
	ErrTicketInvalid   = errors.New("sse ticket is invalid or expired")
	ErrTicketExpired   = errors.New("sse ticket has expired")
)

type TicketInfo struct {
	UserID    uuid.UUID
	TenantID  uuid.UUID
	ExpiresAt time.Time
}

type TicketStore interface {
	Issue(userID, tenantID uuid.UUID) (rawTicket string, err error)
	Redeem(rawTicket string) (*TicketInfo, error)
}

// ================================================================
// InMemoryTicketStore
// ================================================================

type InMemoryTicketStore struct {
	mu      sync.Mutex
	tickets map[string]*TicketInfo // key: hex(SHA-256(raw))
	ttl     time.Duration
}

func NewInMemoryTicketStore(ttl time.Duration) *InMemoryTicketStore {
	s := &InMemoryTicketStore{
		tickets: make(map[string]*TicketInfo),
		ttl:     ttl,
	}
	go s.cleanupLoop()
	return s
}

// Issue — генерирует CSPRNG ticket и регистрирует его хеш
func (s *InMemoryTicketStore) Issue(userID, tenantID uuid.UUID) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(b) // 43 URL-safe символа
	key := hashTicketKey(raw)

	s.mu.Lock()
	s.tickets[key] = &TicketInfo{
		UserID:    userID,
		TenantID:  tenantID,
		ExpiresAt: time.Now().Add(s.ttl),
	}
	s.mu.Unlock()

	return raw, nil
}

// Redeem — атомарная валидация + удаление.
// Под mutex: lookup → expiry-check → delete → return.
// Гарантия одноразовости при race: два параллельных Redeem
// одного ticket — ровно один успешен.
func (s *InMemoryTicketStore) Redeem(rawTicket string) (*TicketInfo, error) {
	key := hashTicketKey(rawTicket)

	s.mu.Lock()
	info, ok := s.tickets[key]
	if !ok {
		s.mu.Unlock()
		return nil, ErrTicketInvalid
	}

	// Удаляем ДО проверок — одноразовость даже для истёкшего ticket
	delete(s.tickets, key)
	s.mu.Unlock()

	if time.Now().After(info.ExpiresAt) {
		return nil, ErrTicketExpired
	}
	return info, nil
}

// cleanupLoop — фоновая очистка истёкших (анти memory-leak)
func (s *InMemoryTicketStore) cleanupLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		s.mu.Lock()
		for k, v := range s.tickets {
			if now.After(v.ExpiresAt) {
				delete(s.tickets, k)
			}
		}
		s.mu.Unlock()
	}
}

func hashTicketKey(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}