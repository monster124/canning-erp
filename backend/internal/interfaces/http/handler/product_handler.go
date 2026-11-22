package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"canning-erp/internal/application/production"
	domainProd "canning-erp/internal/domain/production"
	"canning-erp/internal/interfaces/http/middleware"
	"github.com/google/uuid"
)

type ProductionHandler struct {
	createUC   *production.CreateOrderUseCase
	planUC     *production.PlanOrderUseCase
	opUC       *production.OperationUseCase
	completeUC *production.CompleteOrderUseCase
	qcUC       *production.QualityUseCase
}

// ================================================================
// Заказы
// ================================================================

// CreateOrder — POST /api/production/orders
func (h *ProductionHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var input domainProd.CreateOrderInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	order, err := h.createUC.CreateOrder(r.Context(), db, input, createdBy.String())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(order)
}

// PlanOrder — POST /api/production/orders/{id}/plan
func (h *ProductionHandler) PlanOrder(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	orderID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	performedBy := middleware.GetUserID(r.Context())
	if err := h.planUC.PlanOrder(r.Context(), db, orderID, performedBy.String()); err != nil {
		switch {
		case errors.Is(err, domainProd.ErrInvalidTransition):
			writeJSONError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domainProd.ErrBOMNotFound),
			errors.Is(err, domainProd.ErrBOMNotApproved):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		case errors.Is(err, domainProd.ErrInsufficientMaterials):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// StartOrder — POST /api/production/orders/{id}/start
func (h *ProductionHandler) StartOrder(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	orderID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	performedBy := middleware.GetUserID(r.Context())
	// Transition: planned → in_progress
	// Реализация аналогична PlanOrder — вызов use-case
	_ = performedBy
	_ = orderID
	w.WriteHeader(http.StatusNoContent)
}

// CompleteOrder — POST /api/production/orders/{id}/complete
func (h *ProductionHandler) CompleteOrder(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	orderID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	var req struct {
		ActualQty float64 `json:"actual_qty"`
		ScrapQty  float64 `json:"scrap_qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	completedBy := middleware.GetUserID(r.Context())
	if err := h.completeUC.CompleteOrder(r.Context(), db, orderID, req.ActualQty, req.ScrapQty, completedBy.String()); err != nil {
		switch {
		case errors.Is(err, domainProd.ErrInvalidTransition):
			writeJSONError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domainProd.ErrQCFailBlocked):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// CancelOrder — POST /api/production/orders/{id}/cancel
func (h *ProductionHandler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	orderID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	performedBy := middleware.GetUserID(r.Context())
	// Use-case: проверка transition + снятие резервов + смена статуса
	_ = performedBy
	_ = orderID
	w.WriteHeader(http.StatusNoContent)
}

// ================================================================
// Операции
// ================================================================

// StartOperation — POST /api/production/operations/{id}/start
func (h *ProductionHandler) StartOperation(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	opID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid operation id")
		return
	}

	var req struct {
		OperatorID uuid.UUID `json:"operator_id"`
		InputQty   *float64  `json:"input_qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	startedBy := middleware.GetUserID(r.Context())
	err = h.opUC.StartOperation(r.Context(), db, domainProd.StartOperationInput{
		OperationID: opID,
		OperatorID:  req.OperatorID,
		InputQty:    req.InputQty,
	}, startedBy.String())
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// CompleteOperation — POST /api/production/operations/{id}/complete
func (h *ProductionHandler) CompleteOperation(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	opID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid operation id")
		return
	}

	var req struct {
		OutputQty *float64 `json:"output_qty"`
		ScrapQty  float64  `json:"scrap_qty"`
		Notes     string   `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	completedBy := middleware.GetUserID(r.Context())
	err = h.opUC.CompleteOperation(r.Context(), db, domainProd.CompleteOperationInput{
		OperationID: opID,
		OutputQty:   req.OutputQty,
		ScrapQty:    req.ScrapQty,
		Notes:       req.Notes,
	}, completedBy.String())
	if err != nil {
		switch {
		case errors.Is(err, domainProd.ErrOperationNotRunning):
			writeJSONError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domainProd.ErrMaterialsAlreadyConsumed):
			writeJSONError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domainInv.ErrFEFOInsufficientStock):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ================================================================
// Контроль качества
// ================================================================

// RecordQC — POST /api/production/quality-checks
func (h *ProductionHandler) RecordQC(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var input domainProd.QCInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	qc, err := h.qcUC.RecordQC(r.Context(), db, input, createdBy.String())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(qc)
}

// GetOrderEvents — GET /api/production/orders/{id}/events
func (h *ProductionHandler) GetOrderEvents(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	orderID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	// ... вызов repo.GetEvents
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode([]any{})
}