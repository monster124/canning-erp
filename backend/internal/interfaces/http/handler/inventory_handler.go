package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"

	"canning-erp/internal/application/inventory"
	"canning-erp/internal/interfaces/http/middleware"
	"github.com/google/uuid"
)

type InventoryHandler struct {
	receiveUC *inventory.ReceiveUseCase
	issueUC   *inventory.IssueUseCase
	countUC   *inventory.CountUseCase
}

// ================================================================
// Приёмка
// ================================================================

// CreateReceipt — POST /api/inventory/receipts
func (h *InventoryHandler) CreateReceipt(w http.ResponseWriter, r *http.Request) {
	db, err := middleware.GetTenantDB(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "tenant db unavailable")
		return
	}

	var input inventory.ReceiptInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	doc, err := h.receiveUC.CreateReceipt(r.Context(), db, input, createdBy.String())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(doc)
}

// ConfirmReceipt — POST /api/inventory/receipts/{id}/confirm
func (h *InventoryHandler) ConfirmReceipt(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	docID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	if err := h.receiveUC.ConfirmReceipt(r.Context(), db, docID, createdBy.String()); err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ================================================================
// Списание
// ================================================================

// CreateIssue — POST /api/inventory/issues
func (h *InventoryHandler) CreateIssue(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var input inventory.IssueInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	doc, err := h.issueUC.CreateIssue(r.Context(), db, input, createdBy.String())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(doc)
}

// ConfirmIssue — POST /api/inventory/issues/{id}/confirm
// Триггерит FEFO-аллокацию и атомарное списание
func (h *InventoryHandler) ConfirmIssue(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	docID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	if err := h.issueUC.ConfirmIssue(r.Context(), db, docID, createdBy.String()); err != nil {
		// Маппинг доменных ошибок на HTTP-статусы
		switch {
		case errors.Is(err, inventory.ErrInsufficientStock):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		case errors.Is(err, inventory.ErrLotBlocked):
			writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		case errors.Is(err, inventory.ErrDocAlreadyConfirmed):
			writeJSONError(w, http.StatusConflict, err.Error())
		default:
			writeJSONError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ================================================================
// Остатки
// ================================================================

// ListBalances — GET /api/inventory/balances?warehouse_id=...&product_id=...
func (h *InventoryHandler) ListBalances(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	filter := inventory.BalanceFilter{
		Limit:  parseInt(r.URL.Query().Get("limit"), 100),
		Offset: parseInt(r.URL.Query().Get("offset"), 0),
	}
	if wh := r.URL.Query().Get("warehouse_id"); wh != "" {
		id, _ := uuid.Parse(wh)
		filter.WarehouseID = &id
	}
	if pid := r.URL.Query().Get("product_id"); pid != "" {
		id, _ := uuid.Parse(pid)
		filter.ProductID = &id
	}
	filter.OnlyPositive = r.URL.Query().Get("only_positive") == "true"

	balances, err := h.issueUC.repo.ListBalances(r.Context(), db, filter)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(balances)
}

// ================================================================
// Инвентаризация
// ================================================================

// CreateCountSheet — POST /api/inventory/counts
func (h *InventoryHandler) CreateCountSheet(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	var req struct {
		WarehouseID uuid.UUID  `json:"warehouse_id"`
		LocationID  *uuid.UUID `json:"location_id"`
		ProductID   *uuid.UUID `json:"product_id"`
		CountType   string     `json:"count_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	sheet, err := h.countUC.CreateCountSheet(r.Context(), db,
		req.WarehouseID, req.LocationID, req.ProductID, req.CountType, createdBy.String())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(sheet)
}

// UpdateCountLine — PUT /api/inventory/counts/lines/{id}
// Мобильный склад: кладовщик вводит фактическое количество
func (h *InventoryHandler) UpdateCountLine(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	lineID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid line id")
		return
	}

	var req struct {
		QtyCounted float64 `json:"qty_counted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	countedBy := middleware.GetUserID(r.Context())
	if err := h.countUC.UpdateCountLine(r.Context(), db, lineID, req.QtyCounted, countedBy.String()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseInt(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

// PreviewIssue — GET /api/inventory/issues/{id}/fefe-preview
// Возвращает предварительную FEFO-аллокацию без фактического списания.
// Используется UI для показа кладовщику, из каких партий будет списание.
func (h *InventoryHandler) PreviewIssue(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	docID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	result, err := h.issueUC.PreviewIssue(r.Context(), db, docID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// AllocateFromSpecificLot — POST /api/inventory/issues/{id}/allocate-lot
// Ручной выбор партии кладовщиком (мобильный склад)
func (h *InventoryHandler) AllocateFromSpecificLot(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())
	docID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	var req struct {
		LineID   uuid.UUID `json:"line_id"`
		LotID    uuid.UUID `json:"lot_id"`
		Quantity float64   `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// ... вызов use-case для ручной аллокации
}