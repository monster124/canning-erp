package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

type IssueUseCase struct {
	repo    domainInv.Repository
	fefo    domainInv.FEFOAllocator
	logger  *slog.Logger
	timeout time.Duration
}

func NewIssueUseCase(
	repo domainInv.Repository,
	fefo domainInv.FEFOAllocator,
	logger *slog.Logger,
) *IssueUseCase {
	return &IssueUseCase{
		repo:    repo,
		fefo:    fefo,
		logger:  logger,
		timeout: 30 * time.Second,
	}
}

// ================================================================
// ConfirmIssue — подтверждение списания с FEFO
// ================================================================

func (uc *IssueUseCase) ConfirmIssue(
	ctx context.Context,
	db *sql.DB,
	docID uuid.UUID,
	confirmedBy string,
) error {

	// 1. Контекст с таймаутом
	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	// 2. Читаем документ и строки (без блокировки — для получения параметров)
	doc, err := uc.repo.GetIssueDoc(ctx, db, docID)
	if err != nil {
		return fmt.Errorf("get issue doc: %w", err)
	}
	if doc.Status != domainInv.DocDraft {
		return domainInv.ErrDocAlreadyConfirmed
	}

	lines, err := uc.repo.GetIssueLines(ctx, db, docID)
	if err != nil {
		return fmt.Errorf("get issue lines: %w", err)
	}
	
	// ── ПОСЛЕ: прогрев конвертера ДО BeginTx (tx не даёт db) ──
	var conv *domainUOM.Converter
	if uc.uomResolver != nil {
		conv, err = uc.uomResolver.Converter(ctx, db)
		if err != nil {
			return fmt.Errorf("warmup uom converter: %w", err)
		}
	}

	// 3. Открываем транзакцию с Repeatable Read
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() // Safe: no-op if Commit succeeds

	// 4. Блокируем документ (предотвращаем двойное подтверждение)
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM issue_documents WHERE id = $1 FOR UPDATE
	`, docID).Scan(&status)
	if err != nil {
		return fmt.Errorf("lock issue doc: %w", err)
	}
	if status != string(domainInv.DocDraft) {
		return domainInv.ErrDocAlreadyConfirmed
	}

	// 5. FEFO-аллокация для каждой строки — ВНУТРИ транзакции
	var allAllocations []domainInv.FEFOAllocation
	var allWarnings []domainInv.FEFOWarning

	for _, line := range lines {
		req := domainInv.FEFORequest{
			ProductID:    line.ProductID,
 			WarehouseID:  doc.WarehouseID,
 			LocationID:   line.LocationID,
 			LotID:        line.LotID,
 			Quantity:     line.Quantity,
 			UOMID:        line.UOMID,

			// Для production-списания: разрешаем near-expiry (сырьё нужно срочно)
			AllowNearExpiry: doc.IssueReason == "production",
			NearExpiryDays:   7,

			// Для scrap: разрешаем списание истёкших
			AllowExpired: doc.IssueReason == "scrap",
		}

		result, err := uc.fefo.AllocateWithConverter(ctx, tx, req, conv)
		if err != nil {
			// Детальное логирование ошибки
			uc.logger.Error("fefe allocation failed",
				"doc_id", docID,
				"product_id", line.ProductID,
				"quantity", line.Quantity,
				"error", err,
			)

			// Маппинг ошибок
			if errors.Is(err, domainInv.ErrFEFOInsufficientStock) {
				return fmt.Errorf("product %s: %w", line.ProductID, err)
			}
			if errors.Is(err, domainInv.ErrFEFOAllLotsExpired) {
				return fmt.Errorf("product %s: %w", line.ProductID, err)
			}
			if errors.Is(err, domainInv.ErrFEFOAllLotsBlocked) {
				return fmt.Errorf("product %s: %w", line.ProductID, err)
			}
			return fmt.Errorf("allocate product %s: %w", line.ProductID, err)
		}

		allAllocations = append(allAllocations, result.Allocations...)
		allWarnings = append(allWarnings, result.Warnings...)
	}

	// 6. Запись движений (триггеры обновят lot.qty_available и stock_balances)
	for _, alloc := range allAllocations {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_movements
				(movement_type, product_id, lot_id,
				 from_warehouse_id, from_location_id,
				 quantity, uom_id, doc_type, doc_id, doc_number, created_by)
			VALUES ('issue', $1, $2, $3,
			        (SELECT location_id FROM stock_lots WHERE id = $2),
			        $4, $5, 'issue', $6, $7, $8)
		`,
			alloc.ProductID, alloc.LotID, doc.WarehouseID,
			alloc.Quantity, alloc.UOMID, docID, doc.DocNumber, confirmedBy,
		)
		if err != nil {
			return fmt.Errorf("insert issue movement for lot %s: %w", alloc.LotID, err)
		}
	}

	// 7. Обновление статуса документа
	_, err = tx.ExecContext(ctx, `
		UPDATE issue_documents
		SET status = 'confirmed', updated_at = now(), updated_by = $2
		WHERE id = $1
	`, docID, confirmedBy)
	if err != nil {
		return fmt.Errorf("update issue status: %w", err)
	}

	// 8. Запись алертов в audit_log (near-expiry, skipped expired)
	for _, w := range allWarnings {
		_, _ = tx.ExecContext(ctx, `
			INSERT INTO auth_audit_log (event_type, details, created_at)
			VALUES ('fefe_warning', $1, now())
		`, fmt.Sprintf(`{"doc_id":"%s","type":"%s","lot":"%s","msg":"%s"}`,
			docID, w.Type, w.LotNumber, w.Message))
	}

	// 9. Коммит — атомарное завершение
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit issue: %w", err)
	}

	uc.logger.Info("issue confirmed with FEFO",
		"doc_id", docID,
		"doc_number", doc.DocNumber,
		"allocations", len(allAllocations),
		"warnings", len(allWarnings),
		"confirmed_by", confirmedBy,
	)

	return nil
}

// ================================================================
// PreviewIssue — предварительный просмотр FEFO-аллокации (для UI)
// ================================================================

func (uc *IssueUseCase) PreviewIssue(
	ctx context.Context,
	db *sql.DB,
	docID uuid.UUID,
) (*domainInv.FEFOPreviewResult, error) {

	doc, err := uc.repo.GetIssueDoc(ctx, db, docID)
	if err != nil {
		return nil, fmt.Errorf("get issue doc: %w", err)
	}

	lines, err := uc.repo.GetIssueLines(ctx, db, docID)
	if err != nil {
		return nil, fmt.Errorf("get issue lines: %w", err)
	}

	var previews []domainInv.FEFOResult
	for _, line := range lines {
		req := domainInv.FEFORequest{
			ProductID:      line.ProductID,
			WarehouseID:    doc.WarehouseID,
			Quantity:       line.Quantity,
			UOMID:          line.UOMID,
			AllowNearExpiry: doc.IssueReason == "production",
			NearExpiryDays:  7,
		}

		result, err := uc.fefo.Preview(ctx, db, req)
		if err != nil {
			previews = append(previews, domainInv.FEFOResult{
				Allocations:   nil,
				TotalAllocated: 0,
				TotalAvailable: 0,
				Warnings: []domainInv.FEFOWarning{{
					Type:    "allocation_error",
					Message: err.Error(),
				}},
			})
			continue
		}
		previews = append(previews, *result)
	}

	return &domainInv.FEFOPreviewResult{
		DocID:    docID,
		Previews: previews,
	}, nil
}
