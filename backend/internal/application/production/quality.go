package production

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainProd "canning-erp/internal/domain/production"
	"github.com/google/uuid"
)

type QualityUseCase struct {
	repo   domainProd.Repository
	logger *slog.Logger
}

func NewQualityUseCase(repo domainProd.Repository, logger *slog.Logger) *QualityUseCase {
	return &QualityUseCase{repo: repo, logger: logger}
}

// RecordQC — запись результата контроля качества
func (uc *QualityUseCase) RecordQC(
	ctx context.Context,
	db *sql.DB,
	input domainProd.QCInput,
	createdBy string,
) (*domainProd.QualityCheck, error) {

	// Валидация
	if input.OrderID == uuid.Nil {
		return nil, fmt.Errorf("order_id is required")
	}
	if input.Result == "" {
		return nil, fmt.Errorf("result is required")
	}

	qc := &domainProd.QualityCheck{
		ID:            uuid.New(),
		OrderID:       input.OrderID,
		BatchID:       input.BatchID,
		OperationID:   input.OperationID,
		CheckType:     input.CheckType,
		Name:          input.Name,
		Result:        input.Result,
		MeasuredValue: input.MeasuredValue,
		Unit:          input.Unit,
		SpecMin:       input.SpecMin,
		SpecMax:       input.SpecMax,
		SpecTarget:    input.SpecTarget,
		CheckedBy:     createdBy,
		CheckedAt:     time.Now(),
		Notes:         input.Notes,
		CreatedBy:     createdBy,
	}

	if err := uc.repo.CreateQC(ctx, db, qc); err != nil {
		return nil, fmt.Errorf("create qc: %w", err)
	}

	// Если QC fail → алерт
	if input.Result == domainProd.QCFail {
		uc.logger.Warn("quality check failed",
			"order_id", input.OrderID,
			"check_type", input.CheckType,
			"name", input.Name,
			"measured", input.MeasuredValue,
		)

		// Авто-перевод заказа в rejected (если заказ в quality_check)
		order, err := uc.repo.GetOrderByID(ctx, db, input.OrderID)
		if err == nil && order.Status == domainProd.StatusQualityCheck {
			_ = uc.repo.UpdateOrderStatus(ctx, db, input.OrderID,
				domainProd.StatusRejected, createdBy)
			_ = uc.repo.RecordEvent(ctx, db, input.OrderID,
				domainProd.StatusQualityCheck, domainProd.StatusRejected,
				"qc_fail", createdBy, map[string]any{
					"check_name": input.Name,
					"check_type": input.CheckType,
				})
		}
	}

	return qc, nil
}