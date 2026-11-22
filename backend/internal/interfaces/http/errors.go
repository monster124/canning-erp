package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"canning-erp/internal/domain/bom"
	"canning-erp/internal/domain/inventory"
	"canning-erp/internal/domain/mrp"
	"canning-erp/internal/domain/procurement"
	"canning-erp/internal/domain/production"
	"canning-erp/internal/domain/report"
	"canning-erp/internal/domain/tenant"
	"canning-erp/internal/domain/uom"
	"canning-erp/internal/domain/user"
	"canning-erp/internal/interfaces/http/middleware"
	
	adminapp "canning-erp/internal/application/admin"
	"canning-erp/internal/domain/procurement"
	"canning-erp/internal/domain/uom"
)

// ================================================================
// RespondError — ЕДИНАЯ точка маппинга доменных ошибок → HTTP.
//
// Правила:
//   1. Доменная ошибка (из errorMappings) → её статус + err.Error()
//      (доменные сообщения безопасны — мы их написали сами)
//   2. Всё остальное → 500 + generic "internal error".
//      Полный err — в лог с request_id. НИКОГДА наружу:
//      SQL-тексты, имена таблиц, пути файлов, stack.
// ================================================================

type AppError struct {
	Error     string `json:"error"`
	Code      string `json:"code,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type errorMapping struct {
	err    error
	status int
}

// Порядок не важен: errors.Is проходит всю цепочку wrapped-ошибок.
var errorMappings = []errorMapping{
	// ── 401 Unauthorized ──
	{user.ErrInvalidCredentials, http.StatusUnauthorized},
	{tenant.ErrSuperAdminInvalidCreds, http.StatusUnauthorized},
	{tenant.ErrSuperAdminRefreshInvalid, http.StatusUnauthorized},

	// ── 403 Forbidden ──
	{user.ErrAccountLocked, http.StatusForbidden},
	{user.ErrAccountDisabled, http.StatusForbidden},
	{tenant.ErrSuperAdminLocked, http.StatusForbidden},
	{tenant.ErrSuperAdminDisabled, http.StatusForbidden},

	// ── 404 Not Found ──
	{user.ErrNotFound, http.StatusNotFound},
	{tenant.ErrNotFound, http.StatusNotFound},
	{tenant.ErrSuperAdminNotFound, http.StatusNotFound},
	{inventory.ErrLotNotFound, http.StatusNotFound},
	{inventory.ErrDocNotFound, http.StatusNotFound},
	{production.ErrOrderNotFound, http.StatusNotFound},
	{production.ErrOperationNotFound, http.StatusNotFound},
	{production.ErrBatchNotFound, http.StatusNotFound},
	{mrp.ErrRunNotFound, http.StatusNotFound},
	{mrp.ErrRecommendationNotFound, http.StatusNotFound},
	{report.ErrReportNotFound, http.StatusNotFound},
	{bom.ErrHeaderNotFound, http.StatusNotFound},
	{bom.ErrVersionNotFound, http.StatusNotFound},
	{bom.ErrLineNotFound, http.StatusNotFound},
	{bom.ErrProductNotFound, http.StatusNotFound},

	// ── 409 Conflict ──
	{inventory.ErrDocAlreadyConfirmed, http.StatusConflict},
	{inventory.ErrDocAlreadyCancelled, http.StatusConflict},
	{production.ErrInvalidTransition, http.StatusConflict},
	{production.ErrOperationAlreadyDone, http.StatusConflict},
	{production.ErrOperationNotRunning, http.StatusConflict},
	{production.ErrMaterialsAlreadyConsumed, http.StatusConflict},
	{mrp.ErrRecommendationAlreadyActioned, http.StatusConflict},
	{bom.ErrVersionNotDraft, http.StatusConflict},
	{bom.ErrVersionNotApproved, http.StatusConflict},
	{bom.ErrHeaderAlreadyExists, http.StatusConflict},
	{bom.ErrDuplicateComponent, http.StatusConflict},

	// ── 422 Unprocessable Entity (бизнес-правила) ──
	{inventory.ErrInsufficientStock, http.StatusUnprocessableEntity},
	{inventory.ErrLotBlocked, http.StatusUnprocessableEntity},
	{inventory.ErrInvalidQuantity, http.StatusUnprocessableEntity},
	{inventory.ErrTransferSameLocation, http.StatusUnprocessableEntity},
	{inventory.ErrFEFOInsufficientStock, http.StatusUnprocessableEntity},
	{inventory.ErrFEFOAllLotsExpired, http.StatusUnprocessableEntity},
	{inventory.ErrFEFOAllLotsBlocked, http.StatusUnprocessableEntity},
	{inventory.ErrFEFOLotExpired, http.StatusUnprocessableEntity},
	{inventory.ErrFEFOLotBlocked, http.StatusUnprocessableEntity},
	{inventory.ErrFEFOLotInsufficient, http.StatusUnprocessableEntity},
	{production.ErrBOMNotApproved, http.StatusUnprocessableEntity},
	{production.ErrBOMNotFound, http.StatusUnprocessableEntity},
	{production.ErrInsufficientMaterials, http.StatusUnprocessableEntity},
	{production.ErrNotAllOperationsDone, http.StatusUnprocessableEntity},
	{production.ErrQCFailBlocked, http.StatusUnprocessableEntity},
	{mrp.ErrNoOrdersToProcess, http.StatusUnprocessableEntity},
	{report.ErrInvalidParameter, http.StatusBadRequest},
	{report.ErrUnsupportedFormat, http.StatusBadRequest},
	{bom.ErrNoLines, http.StatusUnprocessableEntity},
	{bom.ErrComponentNotFound, http.StatusUnprocessableEntity},
	{bom.ErrComponentInactive, http.StatusUnprocessableEntity},
	{bom.ErrComponentRequired, http.StatusBadRequest},
	{bom.ErrComponentIsSelf, http.StatusUnprocessableEntity},
	{bom.ErrCircularReference, http.StatusUnprocessableEntity},
	{bom.ErrInvalidQuantity, http.StatusBadRequest},
	{bom.ErrInvalidScrapFactor, http.StatusBadRequest},
	{bom.ErrInvalidPeriod, http.StatusBadRequest},
	{bom.ErrProductTypeNoBOM, http.StatusUnprocessableEntity},
	{bom.ErrUOMNotFound, http.StatusBadRequest},
	
	// ── Procurement (Шаг 12: PO вместо receipt) ──
	{procurement.ErrPONotFound, http.StatusNotFound},
	{procurement.ErrPOLineNotFound, http.StatusNotFound},
	{procurement.ErrInvalidPOTransition, http.StatusConflict},
	{procurement.ErrPOHasReceipts, http.StatusConflict},
	{procurement.ErrNoLines, http.StatusBadRequest},
	{procurement.ErrReceiveExceeds, http.StatusUnprocessableEntity},
	{procurement.ErrSupplierInactive, http.StatusUnprocessableEntity},
	{procurement.ErrProductInactive, http.StatusUnprocessableEntity},
	{procurement.ErrInvalidQty, http.StatusBadRequest},
	{procurement.ErrInvalidPrice, http.StatusBadRequest},

	// ── UoM-домен (конверсия в FEFO/MRP/Receive) ──
	{uom.ErrIncompatibleCategories, http.StatusUnprocessableEntity},
	{uom.ErrNegativeQuantity, http.StatusBadRequest},
	{uom.ErrUnitNotFound, http.StatusBadRequest},

	// ── Admin (self-ограничения) ──
	{adminapp.ErrCannotDeactivateSelf, http.StatusConflict},
	{adminapp.ErrCannotResetOwnPassword, http.StatusBadRequest},
}

// RespondError — единый обработчик ошибок для всех хендлеров
func RespondError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	requestID := middleware.GetRequestID(r.Context())

	for _, m := range errorMappings {
		if errors.Is(err, m.err) {
			writeAppError(w, m.status, err.Error(), "", requestID)
			return
		}
	}

	// Неизвестная ошибка → 500. Полный контекст в лог, наружу — generic.
	logger.Error("internal error",
		"error", err,
		"request_id", requestID,
		"method", r.Method,
		"path", r.URL.Path,
	)
	writeAppError(w, http.StatusInternalServerError, "internal error", "internal_error", requestID)
}

func writeAppError(w http.ResponseWriter, status int, msg, code, requestID string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(AppError{
		Error:     msg,
		Code:      code,
		RequestID: requestID,
	})
}