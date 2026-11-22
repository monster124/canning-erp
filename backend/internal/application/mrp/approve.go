package mrp

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainMRP "canning-erp/internal/domain/mrp"
	domainProc "canning-erp/internal/domain/procurement"
	"github.com/google/uuid"
)

// ApproveResult — результат утверждения рекомендации:
// созданный черновик заказа поставщику (НЕ receipt!).
type ApproveResult struct {
	PurchaseOrderID uuid.UUID `json:"purchase_order_id"`
	PONumber        string    `json:"po_number"`
}

type ApproveRecommendationUseCase struct {
	repo   domainMRP.Repository
	poRepo domainProc.Repository // ← обязателен: создаём PurchaseOrder, не receipt
	logger *slog.Logger
}

func NewApproveRecommendationUseCase(
	repo domainMRP.Repository,
	poRepo domainProc.Repository,
	logger *slog.Logger,
) *ApproveRecommendationUseCase {
	return &ApproveRecommendationUseCase{
		repo:   repo,
		poRepo: poRepo,
		logger: logger,
	}
}

// Approve — утверждение рекомендации → создание заказа поставщику (POSent)
// в общей транзакции со сменой статуса рекомендации.
func (uc *ApproveRecommendationUseCase) Approve(
	ctx context.Context,
	db *sql.DB,
	recID uuid.UUID,
	approvedBy string,
) (*ApproveResult, error) {

	// ── 1. Получаем рекомендацию ──
	//
	// Текущая сигнатура репозитория не имеет GetRecommendationByID —
	// выбираем из списка по run (runID=nil, без фильтра статуса).
	// ПРЕДЛОЖЕНИЕ: добавить в domainMRP.Repository метод
	//   GetRecommendationByID(ctx, db, id) (*MRPRecommendation, error)
	// и заменить этот блок на один вызов (меньше чтений, точечный SELECT).
	recs, err := uc.repo.GetRecommendationsByRun(ctx, db, uuid.Nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get recommendations: %w", err)
	}

	var rec *domainMRP.MRPRecommendation
	for _, r := range recs {
		if r.ID == recID {
			rec = r
			break
		}
	}
	if rec == nil {
		return nil, domainMRP.ErrRecommendationNotFound
	}

	// ── 2. Статус-проверка ──
	if rec.Status != domainMRP.RecDraft {
		return nil, domainMRP.ErrRecommendationAlreadyActioned
	}

	// ── 3. Некуда заказывать ──
	if rec.SupplierID == nil {
		return nil, domainMRP.ErrRecommendationNotFound
	}

	// ── 4. Транзакция ──
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() // no-op if committed

	// ── 5. PurchaseOrder (НЕ receipt!) ──
	po := &domainProc.PurchaseOrder{
		ID:           uuid.New(),
		PONumber:     generatePONumber(),
		SupplierID:   *rec.SupplierID,
		Status:       domainProc.POSent, // MRP-approve → сразу отправлен
		ExpectedDate: &rec.EarliestNeedDate,
		Currency:     rec.Currency,
		TotalValue:   rec.RoundedOrderQty * rec.UnitPrice,
		Notes:        fmt.Sprintf("Auto-generated from MRP recommendation %s", rec.ID),
		CreatedBy:    approvedBy,
		UpdatedBy:    approvedBy,
	}
	lines := []domainProc.PurchaseOrderLine{
		{
			ProductID: rec.ProductID,
			Quantity:  rec.RoundedOrderQty,
			UOMID:     rec.UOMID,
			UnitPrice: rec.UnitPrice,
		},
	}

	if err := uc.poRepo.CreatePO(ctx, tx, po, lines); err != nil {
		return nil, fmt.Errorf("create po: %w", err)
	}

	// ── 6. Связываем рекомендацию с заказом ──
	if _, err := tx.ExecContext(ctx, `
		UPDATE mrp_recommendations
		SET purchase_order_id = $2,
		    approved_at = now(),
		    updated_at = now()
		WHERE id = $1
	`, recID, po.ID); err != nil {
		return nil, fmt.Errorf("link recommendation to po: %w", err)
	}

	// ── 7. Статус рекомендации → approved ──
	if err := uc.repo.UpdateRecommendationStatus(ctx, tx, recID,
		domainMRP.RecApproved, approvedBy); err != nil {
		return nil, fmt.Errorf("update recommendation status: %w", err)
	}

	// ── 8. Commit ──
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("mrp recommendation approved",
		"rec_id", recID,
		"purchase_order_id", po.ID,
		"po_number", po.PONumber,
		"product_id", rec.ProductID,
		"qty", rec.RoundedOrderQty,
		"approved_by", approvedBy,
	)

	return &ApproveResult{
		PurchaseOrderID: po.ID,
		PONumber:        po.PONumber,
	}, nil
}

// Reject — отклонение рекомендации (без изменений)
func (uc *ApproveRecommendationUseCase) Reject(
	ctx context.Context,
	db *sql.DB,
	recID uuid.UUID,
	rejectedBy string,
	reason string,
) error {

	if err := uc.repo.UpdateRecommendationStatus(ctx, db, recID,
		domainMRP.RecRejected, rejectedBy); err != nil {
		return fmt.Errorf("reject recommendation: %w", err)
	}

	uc.logger.Info("mrp recommendation rejected",
		"rec_id", recID,
		"reason", reason,
		"rejected_by", rejectedBy,
	)

	return nil
}

// generatePONumber — "PO-YYYYMMDD-<nano%10000>"
func generatePONumber() string {
	now := time.Now()
	return fmt.Sprintf("PO-%s-%d", now.Format("20060102"), now.UnixNano()%10000)
}