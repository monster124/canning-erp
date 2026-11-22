package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"canning-erp/internal/application/production"
	"canning-erp/internal/domain/production"
	"canning-erp/internal/interfaces/http"
	"canning-erp/internal/interfaces/http/middleware"
)

type ProductionHandler struct {
	createOrderUC *production.CreateOrderUseCase
	planOrderUC   *production.PlanOrderUseCase
	lifecycleUC   *production.OrderLifecycleUseCase
	logger        *slog.Logger
}

func NewProductionHandler(
	createOrderUC *production.CreateOrderUseCase,
	planOrderUC *production.PlanOrderUseCase,
	lifecycleUC *production.OrderLifecycleUseCase,
	logger *slog.Logger,
) *ProductionHandler {
	return &ProductionHandler{
		createOrderUC: createOrderUC,
		planOrderUC:   planOrderUC,
		lifecycleUC:   lifecycleUC,
		logger:        logger,
	}
}

// ── CreateOrder: POST /api/production/orders ──
func (h *ProductionHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req production.CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.WriteBadRequest(w, "invalid JSON body")
		return
	}

	orderID, err := h.createOrderUC.Execute(r.Context(), &req)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"id": orderID})
}

// ── PlanOrder: POST /api/production/orders/{id}/plan ──
func (h *ProductionHandler) PlanOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}

	result, err := h.planOrderUC.Execute(r.Context(), orderID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}

// ── StartOrder: POST /api/production/orders/{id}/start ──
func (h *ProductionHandler) StartOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		httperr.WriteUnauthorized(w, "user not authenticated")
		return
	}

	if err := h.lifecycleUC.Start(r.Context(), orderID, userID); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── CompleteOrder: POST /api/production/orders/{id}/complete ──
func (h *ProductionHandler) CompleteOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		httperr.WriteUnauthorized(w, "user not authenticated")
		return
	}

	result, err := h.lifecycleUC.Complete(r.Context(), orderID, userID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(result)
}

// ── CancelOrder: POST /api/production/orders/{id}/cancel ──
// Тело: { "reason": "..." } — причина отмены обязательна.
func (h *ProductionHandler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.WriteBadRequest(w, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		httperr.WriteBadRequest(w, "cancel reason is required")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		httperr.WriteUnauthorized(w, "user not authenticated")
		return
	}

	if err := h.lifecycleUC.Cancel(r.Context(), orderID, userID, req.Reason); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── GetOrderEvents: GET /api/production/orders/{id}/events ──
func (h *ProductionHandler) GetOrderEvents(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}

	events, err := h.lifecycleUC.GetEvents(r.Context(), orderID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"events": events})
}

// ── StartOperation: POST /api/production/orders/{id}/operations/{opId}/start ──
func (h *ProductionHandler) StartOperation(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}
	opID, err := parseUUID(r.PathValue("opId"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid operation id")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		httperr.WriteUnauthorized(w, "user not authenticated")
		return
	}

	if err := h.lifecycleUC.StartOperation(r.Context(), orderID, opID, userID); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── CompleteOperation: POST /api/production/orders/{id}/operations/{opId}/complete ──
func (h *ProductionHandler) CompleteOperation(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}
	opID, err := parseUUID(r.PathValue("opId"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid operation id")
		return
	}

	var req struct {
		QtyOK    *float64 `json:"qty_ok"`
		QtyScrap *float64 `json:"qty_scrap"`
		Notes    string   `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.WriteBadRequest(w, "invalid JSON body")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		httperr.WriteUnauthorized(w, "user not authenticated")
		return
	}

	if err := h.lifecycleUC.CompleteOperation(r.Context(), orderID, opID, userID, req.QtyOK, req.Scrap, req.Notes); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── RecordQC: POST /api/production/orders/{id}/quality ──
func (h *ProductionHandler) RecordQC(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseUUID(r.PathValue("id"))
	if err != nil {
		httperr.WriteBadRequest(w, "invalid order id")
		return
	}

	var req production.RecordQCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httperr.WriteBadRequest(w, "invalid JSON body")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		httperr.WriteUnauthorized(w, "user not authenticated")
		return
	}

	if err := h.lifecycleUC.RecordQC(r.Context(), orderID, userID, &req); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}