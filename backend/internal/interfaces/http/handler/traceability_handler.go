package handler

import (
	"encoding/json"
	"net/http"

	domainReport "canning-erp/internal/domain/report"
	"canning-erp/internal/interfaces/http/middleware"
	httperr "canning-erp/internal/interfaces/http"
	"github.com/google/uuid"
)

type TraceabilityHandler struct {
	traceUC *report.TraceabilityService
	logger  *slog.Logger
}

// Trace — GET /api/reports/traceability?lot_id=...&direction=forward|backward
func (h *TraceabilityHandler) Trace(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	lotID, err := uuid.Parse(r.URL.Query().Get("lot_id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "lot_id query parameter (UUID) is required")
		return
	}

	direction := domainReport.TraceDirection(r.URL.Query().Get("direction"))
	if direction != domainReport.TraceForward && direction != domainReport.TraceBackward {
		direction = domainReport.TraceForward // default
	}

	result, err := h.traceUC.Trace(r.Context(), db, lotID, direction)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}