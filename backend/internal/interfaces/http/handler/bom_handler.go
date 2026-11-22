package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	bomapp "canning-erp/internal/application/bom"
	domainBOM "canning-erp/internal/domain/bom"
	"canning-erp/internal/interfaces/http/middleware"
	"github.com/google/uuid"
)

type BOMHandler struct {
	createUC  *bomapp.CreateBOMUseCase
	versionUC *bomapp.VersionUseCase
	lineUC    *bomapp.LineUseCase
	approveUC *bomapp.ApproveUseCase
	queryUC   *bomapp.QueryUseCase
}

func NewBOMHandler(
	createUC *bomapp.CreateBOMUseCase,
	versionUC *bomapp.VersionUseCase,
	lineUC *bomapp.LineUseCase,
	approveUC *bomapp.ApproveUseCase,
	queryUC *bomapp.QueryUseCase,
) *BOMHandler {
	return &BOMHandler{
		createUC: createUC, versionUC: versionUC,
		lineUC: lineUC, approveUC: approveUC, queryUC: queryUC,
	}
}

// CreateBOM — POST /api/bom
func (h *BOMHandler) CreateBOM(w http.ResponseWriter, r *http.Request) {
	db, err := middleware.GetTenantDB(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "tenant db unavailable")
		return
	}

	var input domainBOM.CreateBOMInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	result, err := h.createUC.Execute(r.Context(), db, input, createdBy.String())
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(result)
}

// CreateVersion — POST /api/bom/{id}/versions
func (h *BOMHandler) CreateVersion(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	headerID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid header id")
		return
	}

	var input domainBOM.CreateVersionInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	input.HeaderID = headerID

	createdBy := middleware.GetUserID(r.Context())
	version, err := h.versionUC.CreateDraft(r.Context(), db, input, createdBy.String())
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(version)
}

// AddLine — POST /api/bom/versions/{id}/lines
func (h *BOMHandler) AddLine(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	versionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid version id")
		return
	}

	var input domainBOM.LineInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	createdBy := middleware.GetUserID(r.Context())
	line, err := h.lineUC.AddLine(r.Context(), db, versionID, input, createdBy.String())
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(line)
}

// UpdateLine — PUT /api/bom/versions/{id}/lines/{lineId}
func (h *BOMHandler) UpdateLine(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	versionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid version id")
		return
	}
	lineID, err := uuid.Parse(r.PathValue("lineId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid line id")
		return
	}

	var input domainBOM.LineInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updatedBy := middleware.GetUserID(r.Context())
	line, err := h.lineUC.UpdateLine(r.Context(), db, versionID, lineID, input, updatedBy.String())
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(line)
}

// RemoveLine — DELETE /api/bom/versions/{id}/lines/{lineId}
func (h *BOMHandler) RemoveLine(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	versionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid version id")
		return
	}
	lineID, err := uuid.Parse(r.PathValue("lineId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid line id")
		return
	}

	if err := h.lineUC.RemoveLine(r.Context(), db, versionID, lineID); err != nil {
		mapBOMError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Approve — POST /api/bom/versions/{id}/approve
func (h *BOMHandler) Approve(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	versionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid version id")
		return
	}

	approvedBy := middleware.GetUserID(r.Context())
	if err := h.approveUC.Execute(r.Context(), db, versionID, approvedBy.String()); err != nil {
		mapBOMError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Archive — POST /api/bom/versions/{id}/archive
func (h *BOMHandler) Archive(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	versionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid version id")
		return
	}

	archivedBy := middleware.GetUserID(r.Context())
	if err := h.approveUC.Archive(r.Context(), db, versionID, archivedBy.String()); err != nil {
		mapBOMError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetBOM — GET /api/bom?product_id={uuid}
func (h *BOMHandler) GetBOM(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	productID, err := uuid.Parse(r.URL.Query().Get("product_id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "product_id query parameter is required")
		return
	}

	result, err := h.queryUC.GetBOMByProduct(r.Context(), db, productID)
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// GetVersion — GET /api/bom/versions/{id}
func (h *BOMHandler) GetVersion(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	versionID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid version id")
		return
	}

	result, err := h.queryUC.GetVersion(r.Context(), db, versionID)
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// GetApproved — GET /api/bom/approved?product_id={uuid}
// Точка интеграции для UI production (выбор действующей рецептуры)
func (h *BOMHandler) GetApproved(w http.ResponseWriter, r *http.Request) {
	db, _ := middleware.GetTenantDB(r.Context())

	productID, err := uuid.Parse(r.URL.Query().Get("product_id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "product_id query parameter is required")
		return
	}

	result, err := h.queryUC.GetApprovedVersion(r.Context(), db, productID)
	if err != nil {
		mapBOMError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// ================================================================
// Error mapping — доменные ошибки → HTTP-статусы.
// 500 НИКОГДА не отдаёт err.Error() наружу (см. аудит, Шаг 2 роадмапа).
// ================================================================

func mapBOMError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domainBOM.ErrHeaderNotFound),
		errors.Is(err, domainBOM.ErrVersionNotFound),
		errors.Is(err, domainBOM.ErrLineNotFound),
		errors.Is(err, domainBOM.ErrProductNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())

	case errors.Is(err, domainBOM.ErrVersionNotDraft),
		errors.Is(err, domainBOM.ErrVersionNotApproved),
		errors.Is(err, domainBOM.ErrHeaderAlreadyExists),
		errors.Is(err, domainBOM.ErrDuplicateComponent):
		writeJSONError(w, http.StatusConflict, err.Error())

	case errors.Is(err, domainBOM.ErrNoLines),
		errors.Is(err, domainBOM.ErrComponentNotFound),
		errors.Is(err, domainBOM.ErrComponentInactive),
		errors.Is(err, domainBOM.ErrComponentRequired),
		errors.Is(err, domainBOM.ErrComponentIsSelf),
		errors.Is(err, domainBOM.ErrCircularReference),
		errors.Is(err, domainBOM.ErrInvalidQuantity),
		errors.Is(err, domainBOM.ErrInvalidScrapFactor),
		errors.Is(err, domainBOM.ErrInvalidPeriod),
		errors.Is(err, domainBOM.ErrProductTypeNoBOM),
		errors.Is(err, domainBOM.ErrUOMNotFound):
		writeJSONError(w, http.StatusUnprocessableEntity, err.Error())

	default:
		writeJSONError(w, http.StatusInternalServerError, "internal error")
	}
}