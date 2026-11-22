package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"
	"fmt"

	"github.com/google/uuid"
)

// ================================================================
// SSEHub — Server-Sent Events хаб
//
// Архитектура:
//   - Один хаб на приложение (singleton)
//   - Каналы (channels) по tenant_id
//   - Каждый клиент = одна goroutine для записи в http.Flusher
//   - Heartbeat каждые 30 сек (keep-alive)
//   - Graceful shutdown через context
// ================================================================

type SSEEvent struct {
	Type    string      `json:"type"`     // alert, order_created, stock_updated, mrp_completed, qc_failed
	Payload interface{} `json:"payload"`
}

type SSEClient struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	UserID   uuid.UUID
	Channel  chan SSEEvent
	Closed   chan struct{}
}

type SSEHub struct {
	mu      sync.RWMutex
	clients map[uuid.UUID]*SSEClient        // clientID → client
	tenants map[uuid.UUID]map[uuid.UUID]bool // tenantID → set of clientIDs
	logger  *slog.Logger
}

func NewSSEHub(logger *slog.Logger) *SSEHub {
	return &SSEHub{
		clients: make(map[uuid.UUID]*SSEClient),
		tenants: make(map[uuid.UUID]map[uuid.UUID]bool),
		logger:  logger,
	}
}

// Register — регистрирует нового SSE-клиента
func (h *SSEHub) Register(tenantID, userID uuid.UUID) *SSEClient {
	client := &SSEClient{
		ID:       uuid.New(),
		TenantID: tenantID,
		UserID:   userID,
		Channel:  make(chan SSEEvent, 64), // Буферизированный канал
		Closed:   make(chan struct{}),
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.clients[client.ID] = client

	if h.tenants[tenantID] == nil {
		h.tenants[tenantID] = make(map[uuid.UUID]bool)
	}
	h.tenants[tenantID][client.ID] = true

	h.logger.Debug("sse client registered",
		"client_id", client.ID,
		"tenant_id", tenantID,
		"user_id", userID,
	)

	return client
}

// Unregister — удаляет клиента
func (h *SSEHub) Unregister(clientID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()

	client, ok := h.clients[clientID]
	if !ok {
		return
	}

	close(client.Closed)
	close(client.Channel)

	delete(h.clients, clientID)
	if h.tenants[client.TenantID] != nil {
		delete(h.tenants[client.TenantID], clientID)
		if len(h.tenants[client.TenantID]) == 0 {
			delete(h.tenants, client.TenantID)
		}
	}

	h.logger.Debug("sse client unregistered", "client_id", clientID)
}

// BroadcastToTenant — отправляет событие всем клиентам тенанта
func (h *SSEHub) BroadcastToTenant(tenantID uuid.UUID, event SSEEvent) {
	h.mu.RLock()
	clientIDs := h.tenants[tenantID]
	clients := make([]*SSEClient, 0, len(clientIDs))
	for id := range clientIDs {
		if c, ok := h.clients[id]; ok {
			clients = append(clients, c)
		}
	}
	h.mu.RUnlock()

	for _, client := range clients {
		select {
		case client.Channel <- event:
			// Отправлено
		default:
			// Канал полон — клиент не читает, пропускаем
			h.logger.Warn("sse client channel full, dropping event",
				"client_id", client.ID,
				"event_type", event.Type,
			)
		}
	}
}

// BroadcastToUser — отправляет событие конкретному пользователю
func (h *SSEHub) BroadcastToUser(tenantID, userID uuid.UUID, event SSEEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for id := range h.tenants[tenantID] {
		client := h.clients[id]
		if client != nil && client.UserID == userID {
			select {
			case client.Channel <- event:
			default:
				h.logger.Warn("sse user channel full",
					"client_id", id,
					"user_id", userID,
				)
			}
			return
		}
	}
}

// ServeSSE — HTTP handler для /api/sse (EventSource на фронте)
func (h *SSEHub) ServeSSE(w http.ResponseWriter, r *http.Request) {
	// Проверка: Auth middleware уже проверил JWT и положил tenantID + userID в ctx
	tenantID := getCtxValue[uuid.UUID](r.Context(), "tenant_id")
	userID := getCtxValue[uuid.UUID](r.Context(), "user_id")

	if tenantID == uuid.Nil || userID == uuid.Nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // Отключаем буферизацию в nginx

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	// Регистрируем клиента
	client := h.Register(tenantID, userID)
	defer h.Unregister(client.ID)

	// Отправляем начальное событие (connection established)
	fmt.Fprintf(w, "event: connected\ndata: {\"client_id\":\"%s\"}\n\n", client.ID)
	flusher.Flush()

	// Heartbeat ticker
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()

	ctx := r.Context()

	for {
		select {
		case <-ctx.Done():
			// Клиент отключился
			return

		case <-client.Closed:
			// Хаб закрыл клиента
			return

		case event := <-client.Channel:
			// Отправляем событие
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, data)
			flusher.Flush()

		case <-heartbeat.C:
			// Keep-alive комментарий
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

// Helper: извлечение значения из контекста
func getCtxValue[T any](ctx context.Context, key string) T {
	var zero T
	v := ctx.Value(key)
	if v == nil {
		return zero
	}
	if val, ok := v.(T); ok {
		return val
	}
	return zero
}
