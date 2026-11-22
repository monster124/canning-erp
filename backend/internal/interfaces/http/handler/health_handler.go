package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"canning-erp/internal/interfaces/http/middleware"
)

type HealthHandler struct {
	superAdminDB *sql.DB
	version      string
}

type HealthResponse struct {
	Status    string            `json:"status"`
	Version   string            `json:"version"`
	Timestamp time.Time         `json:"timestamp"`
	Checks    map[string]string `json:"checks"`
}

func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	response := HealthResponse{
		Status:    "ok",
		Version:   h.version,
		Timestamp: time.Now(),
		Checks:    make(map[string]string),
	}

	// Check Super Admin DB
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.superAdminDB.PingContext(ctx); err != nil {
		response.Status = "degraded"
		response.Checks["super_admin_db"] = "error: " + err.Error()
	} else {
		response.Checks["super_admin_db"] = "ok"
	}

	status := http.StatusOK
	if response.Status != "ok" {
		status = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}

// Ready — readiness probe (проверяет что приложение готово к трафику)
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	// Проверяем Super Admin DB
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.superAdminDB.PingContext(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	w.WriteHeader(http.StatusOK)
}