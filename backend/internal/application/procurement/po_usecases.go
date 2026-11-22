package procurement

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainProc "canning-erp/internal/domain/procurement"
	"github.com/google/uuid"
)

// ================================================================
// CreatePO
// ================================================================

type CreatePOUseCase struct {
	repo   domainProc.Repository
	logger *slog.Logger
}

func NewCreatePOUseCase(repo domainProc.Repository, logger *slog.Logger) *CreatePOUseCase {
	return &CreatePOUseCase{repo: repo, logger: logger}
}

func (uc *CreatePOUseCase) Execute(
	ctx context.Context, db *sql.DB,
	input domainProc.CreatePOInput, createdBy string,
) (*domainProc.PurchaseOrder, error) {

	// Валидация
	if len(input.Lines) == 0 {
		return nil, domainProc.ErrNoLines
	}
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, fmt.Errorf("line %d: %w", i+1, domainProc.ErrInvalidQty)
		}
		if l.UnitPrice < 0 {
			return nil, fmt.Errorf("line %d: %w", i+1, domainProc.ErrInvalidPrice)
		}
	}

	// Поставщик активен
	var supplierStatus string
	err := db.QueryRowContext(ctx,
		`SELECT status::text FROM suppliers WHERE id = $1`, input.SupplierID,
	).Scan(&supplierStatus)
	if err != nil {
		return nil, fmt.Errorf("get supplier: %w", err)
	}
	if supplierStatus != "active" {
		return nil, domainProc.ErrSupplierInactive
	}

	// Продукты активны + total
	total := 0.0
	for _, l := range input.Lines {
		var pStatus string
		err = db.QueryRowContext(ctx,
			`SELECT status::text FROM products WHERE id = $1`, l.ProductID,
		).Scan(&pStatus)
		if err != nil {
			return nil, fmt.Errorf("get product %s: %w", l.ProductID, err)
		}
		if pStatus != "active" {
			return nil, fmt.Errorf("%w: %s", domainProc.ErrProductInactive, l.ProductID)
		}
		total += l.Quantity * l.UnitPrice
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	po := &domainProc.PurchaseOrder{
		ID:                  uuid.New(),
		PONumber:            generatePONumber(),
		SupplierID:          input.SupplierID,
		Status:              domainProc.PODraft,
		ExpectedDate:        input.ExpectedDate,
		MRPRecommendationID: input.MRPRecommendationID,
		Currency:            "RUB",
		TotalValue:          total,
		Notes:               input.Notes,
		CreatedBy:           createdBy,
		UpdatedBy:           createdBy,
	}

	lines := make([]domainProc.PurchaseOrderLine, len(input.Lines))
	for i, l := range input.Lines {
		lines[i] = domainProc.PurchaseOrderLine{
			ProductID: l.ProductID,
			Quantity:  l.Quantity,
			UOMID:     l.UOMID,
			UnitPrice: l.UnitPrice,
			Notes:     l.Notes,
		}
	}

	if err := uc.repo.CreatePO(ctx, tx, po, lines); err != nil {
		return nil, fmt.Errorf("create po: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	uc.logger.Info("purchase order created",
		"po_id", po.ID, "po_number", po.PONumber,
		"supplier", input.SupplierID, "lines", len(lines), "total", total)
	return po, nil
}

func generatePONumber() string {
	return fmt.Sprintf("PO-%s-%d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
}

// ================================================================
// Lifecycle: Send / Confirm / Cancel
// ================================================================

type LifecycleUseCase struct {
	repo   domainProc.Repository
	logger *slog.Logger
}

func NewLifecycleUseCase(repo domainProc.Repository, logger *slog.Logger) *LifecycleUseCase {
	return &LifecycleUseCase{repo: repo, logger: logger}
}

func (uc *LifecycleUseCase) transition(
	ctx context.Context, db *sql.DB, poID uuid.UUID, to domainProc.POStatus, by string,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	po, err := uc.repo.GetPOByIDForUpdate(ctx, tx, poID)
	if err != nil {
		return err
	}

	if err := domainProc.ValidatePOTransition(po.Status, to); err != nil {
		return fmt.Errorf("%w: %s → %s", err, po.Status, to)
	}

	// CancelPO: только без приёмок
	if to == domainProc.POCancelled {
		hasReceipts, err := uc.repo.HasActiveReceipts(ctx, tx, poID)
		if err != nil {
			return err
		}
		if hasReceipts {
			return fmt.Errorf("%w: %s", domainProc.ErrPOHasReceipts, po.PONumber)
		}
	}

	if err := uc.repo.UpdateStatus(ctx, tx, poID, to, by); err != nil {
		return err
	}
	return tx.Commit()
}

func (uc *LifecycleUseCase) Send(ctx context.Context, db *sql.DB, poID, by uuid.UUID) error {
	return uc.transition(ctx, db, poID, domainProc.POSent, by.String())
}

func (uc *LifecycleUseCase) Confirm(ctx context.Context, db *sql.DB, poID, by uuid.UUID) error {
	return uc.transition(ctx, db, poID, domainProc.POConfirmed, by.String())
}

func (uc *LifecycleUseCase) Cancel(ctx context.Context, db *sql.DB, poID, by uuid.UUID) error {
	return uc.transition(ctx, db, poID, domainProc.POCancelled, by.String())
}