package handler

import (
	"encoding/json"
	"net/http"
	"time"

	procapp "canning-erp/internal/application/procurement"
	domainProc "canning-erp/internal/domain/procurement"
	"canning-erp/internal/interfaces/http/middleware"
	httperr "canning-erp/internal/interfaces/http"
	"github.com/google/uuid"
)

type ProcurementHandler struct {
	createUC   *procapp.CreatePOUseCase
	lifeUC     *procapp.LifecycleUseCase
	receiveUC  *procapp.ReceiveUseCase
	repo       domainProc.Repository
	logger     *slog.Logger
}

// CreatePO — POST /api/procurement/orders
func (h *ProcurementHandler) CreatePO(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var input domainProc.CreatePOInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	po, err := h.createUC.Execute(r.Context(), db, input, createdBy.String())
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, po)
}

// ListPOs — GET /api/procurement/orders?status=&limit=&offset=
func (h *ProcurementHandler) ListPOs(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	limit, offset := httperr.ParsePagination(r)

	f := domainProc.POFilter{Limit: limit, Offset: offset}
	if s := r.URL.Query().Get("status"); s != "" {
		st := domainProc.POStatus(s)
		f.Status = &st
	}

	pos, total, err := h.repo.ListPOs(r.Context(), db, f)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, httperr.PaginatedResponse[*domainProc.PurchaseOrder]{
		Data: pos, Total: total, Limit: limit, Offset: offset,
	})
}

// GetPO — GET /api/procurement/orders/{id} (со строками)
func (h *ProcurementHandler) GetPO(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	poID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid po id")
		return
	}

	po, err := h.repo.GetPOByID(r.Context(), db, poID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	lines, err := h.repo.GetLinesWithProduct(r.Context(), db, poID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, map[string]any{"po": po, "lines": lines})
}

// Send / Confirm / Cancel — POST /api/procurement/orders/{id}/{action}
func (h *ProcurementHandler) Send(w http.ResponseWriter, r *http.Request)    { h.lifecycle(w, r, h.lifeUC.Send) }
func (h *ProcurementHandler) Confirm(w http.ResponseWriter, r *http.Request) { h.lifecycle(w, r, h.lifeUC.Confirm) }
func (h *ProcurementHandler) Cancel(w http.ResponseWriter, r *http.Request)  { h.lifecycle(w, r, h.lifeUC.Cancel) }

func (h *ProcurementHandler) lifecycle(
	w http.ResponseWriter, r *http.Request,
	fn func(ctx context.Context, db *sql.DB, poID, by uuid.UUID) error,
) {
	db, _ := middleware.GetTenantDB(r.Context())
	poID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid po id")
		return
	}
	by := middleware.GetUserID(r.Context())
	if err := fn(r.Context(), db, poID, by); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Receive — POST /api/procurement/orders/{id}/receive
func (h *ProcurementHandler) Receive(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	poID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid po id")
		return
	}

	var input domainProc.ReceiveInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}
	input.POID = poID

	by := middleware.GetUserID(r.Context())
	result, err := h.receiveUC.Execute(r.Context(), db, input, by.String())
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, result)
}