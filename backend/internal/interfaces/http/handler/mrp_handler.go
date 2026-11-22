package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"canning-erp/internal/application/mrp"
	domainMRP "canning-erp/internal/domain/mrp"
	"canning-erp/internal/interfaces/http/middleware"
	"github.com/google/uuid"
)

type MRPHandler struct {
	runUC      *mrp.MRPService
	approveUC  *mrp.ApproveRecommendationUseCase
}

// ================================================================
// MRP Run
// ================================================================

// RunMRP — POST /api/mrp/runs
// Запуск MRP-прогона
func (h *MRPHandler) RunMRP(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var req domainMRP.RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	runBy := middleware.GetUserID(r.Context())
	result, err := h.runUC.Run(r.Context(), db, req, runBy.String())
	if err != nil {
		switch {
		case errors.Is(err, domainMRP.ErrNoOrdersToProcess):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(result)
}

// GetRun — GET /api/mrp/runs/{id}
func (h *MRPHandler) GetRun(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	runID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, http.StatusBadRequest, "invalid run id")
		return
	}

	run, err := h.repo.GetRunByID(r.Context(), db, runID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, run)
}

// ListRuns — GET /api/mrp/runs
func (h *MRPHandler) ListRuns(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	limit, offset := httperr.ParsePagination(r)

	var statusFilter *domainMRP.RunStatus
	if s := r.URL.Query().Get("status"); s != "" {
		st := domainMRP.RunStatus(s)
		statusFilter = &st
	}

	runs, total, err := h.repo.ListRuns(r.Context(), db, domainMRP.RunFilter{
		Status: statusFilter, Limit: limit, Offset: offset,
	})
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	httperr.WriteJSON(w, http.StatusOK, httperr.PaginatedResponse[*domainMRP.MRPRun]{
		Data: runs, Total: total, Limit: limit, Offset: offset,
	})
}

// ================================================================
// Рекомендации
// ================================================================

// ListRecommendations — GET /api/mrp/runs/{id}/recommendations?status=draft
func (h *MRPHandler) ListRecommendations(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	runID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, h.logger, err)
		return
	}

	limit, offset := httperr.ParsePagination(r)

	var statusFilter *domainMRP.RecommendationStatus
	if s := r.URL.Query().Get("status"); s != "" {
		st := domainMRP.RecommendationStatus(s)
		statusFilter = &st
	}

	recs, total, err := h.repo.GetRecommendationsPaged(r.Context(), db, runID, statusFilter, limit, offset)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	httperr.WriteJSON(w, http.StatusOK, httperr.PaginatedResponse[*domainMRP.MRPRecommendation]{
		Data: recs, Total: total, Limit: limit, Offset: offset,
	})
}

// ApproveRecommendation — POST /api/mrp/recommendations/{id}/approve
func (h *MRPHandler) ApproveRecommendation(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	recID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid recommendation id")
		return
	}

	approvedBy := middleware.GetUserID(r.Context())
	result, err := h.approveUC.Approve(r.Context(), db, recID, userID)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	// 201 + JSON {purchase_order_id, po_number} — клиенту нужен ID созданного PO
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(result)
}

// RejectRecommendation — POST /api/mrp/recommendations/{id}/reject
func (h *MRPHandler) RejectRecommendation(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	recID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid recommendation id")
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	rejectedBy := middleware.GetUserID(r.Context())
	if err := h.approveUC.Reject(r.Context(), db, recID, rejectedBy.String(), req.Reason); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ================================================================
// Параметры MRP по продуктам
// ================================================================

// GetProductParams — GET /api/mrp/params/{product_id}
func (h *MRPHandler) GetProductParams(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	productID, err := uuid.Parse(r.PathValue("product_id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid product id")
		return
	}

	params, err := h.repo.GetProductParam(r.Context(), db, productID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Нет params → отдаём дефолты (не ошибка)
			httperr.WriteJSON(w, http.StatusOK, map[string]any{
				"product_id": productID,
				"safety_stock_qty": 0,
				"order_multiple":   1,
				"lead_time_days":   0,
				"lot_sizing_strategy": "lot_for_lot",
			})
			return
		}
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, params)
}

// UpdateProductParams — PUT /api/mrp/params/{product_id}
func (h *MRPHandler) UpdateProductParams(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	productID, err := uuid.Parse(r.PathValue("product_id"))
	if err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid product id")
		return
	}

	var params domainMRP.MRPProductParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		httperr.WriteError(w, r, http.StatusBadRequest, "invalid request body")
		return
	}

	// Валидация
	if params.SafetyStockQty < 0 || params.OrderMultiple <= 0 || params.LeadTimeDays < 0 {
		httperr.WriteError(w, r, http.StatusBadRequest,
			"safety_stock_qty >= 0, order_multiple > 0, lead_time_days >= 0 required")
		return
	}
	if params.OrderMultiple == 0 {
		params.OrderMultiple = 1
	}
	if params.LotSizingStrategy == "" {
		params.LotSizingStrategy = domainMRP.StrategyLotForLot
	}

	params.ProductID = productID
	params.ID = uuid.New() // для INSERT-ветки upsert
	params.UpdatedBy = middleware.GetUserID(r.Context()).String()

	if err := h.repo.UpsertProductParams(r.Context(), db, &params); err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ================================================================
// Требования (детализация)
// ================================================================

// GetRequirements — GET /api/mrp/runs/{id}/requirements?product_id=...
func (h *MRPHandler) GetRequirements(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	runID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httperr.WriteError(w, r, h.logger, err)
		return
	}

	limit, offset := httperr.ParsePagination(r)

	var productFilter *uuid.UUID
	if pid := r.URL.Query().Get("product_id"); pid != "" {
		id, err := uuid.Parse(pid)
		if err != nil {
			httperr.WriteError(w, r, http.StatusBadRequest, "invalid product_id")
			return
		}
		productFilter = &id
	}

	reqs, total, err := h.repo.GetRequirementsPaged(r.Context(), db, runID, productFilter, limit, offset)
	if err != nil {
		httperr.RespondError(w, r, h.logger, err)
		return
	}

	httperr.WriteJSON(w, http.StatusOK, httperr.PaginatedResponse[*domainMRP.MRPRequirement]{
		Data: reqs, Total: total, Limit: limit, Offset: offset,
	})
}