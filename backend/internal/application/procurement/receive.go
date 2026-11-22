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
// PartialReceive — приёмка по PO.
//
// Атомарно (Repeatable Read):
//   1. FOR UPDATE на PO (запрет параллельного cancel)
//   2. Статус ∈ {sent, confirmed, partially_received}
//   3. FOR UPDATE на строки PO; qty ≤ remaining
//   4. receipt_document (draft) + receipt_lines (po_line_id,
//      unit_cost из строки PO — WAC подхватит триггер при confirm)
//   5. qty_received += qty
//   6. Статус PO: received (все строки полны) | partially_received
//
// Физическое поступление на склад — существующий ConfirmReceipt
// (создаёт партии/движения; WAC-триггер сработает на движении).
// ================================================================

type ReceiveUseCase struct {
	repo   domainProc.Repository
	logger *slog.Logger
}

func NewReceiveUseCase(repo domainProc.Repository, logger *slog.Logger) *ReceiveUseCase {
	return &ReceiveUseCase{repo: repo, logger: logger}
}

type ReceiveResult struct {
	ReceiptID   uuid.UUID `json:"receipt_id"`
	ReceiptNumber string  `json:"receipt_number"`
	POStatus    domainProc.POStatus `json:"po_status"`
}

func (uc *ReceiveUseCase) Execute(
	ctx context.Context, db *sql.DB,
	input domainProc.ReceiveInput, receivedBy string,
) (*ReceiveResult, error) {

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if len(input.Lines) == 0 {
		return nil, domainProc.ErrNoLines
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. Блокируем PO
	po, err := uc.repo.GetPOByIDForUpdate(ctx, tx, input.POID)
	if err != nil {
		return nil, err
	}

	// 2. Статус
	switch po.Status {
	case domainProc.POSent, domainProc.POConfirmed, domainProc.POPartiallyReceived:
		// OK
	default:
		return nil, fmt.Errorf("%w: receive from status %s",
			domainProc.ErrInvalidPOTransition, po.Status)
	}

	// 3. Строки: блокировка + валидация remaining
	receiptID := uuid.New()
	receiptNumber := fmt.Sprintf("RCV-%s", po.PONumber)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO receipt_documents
			(id, doc_number, doc_date, supplier_id, warehouse_id, status,
			 purchase_order_id, notes, created_by, updated_by)
		VALUES ($1, $2, CURRENT_DATE, $3, $4, 'draft', $5, $6, $7, $7)
	`, receiptID, receiptNumber, po.SupplierID, input.WarehouseID, po.ID,
		fmt.Sprintf("Auto: partial receive for %s", po.PONumber), receivedBy)
	if err != nil {
		return nil, fmt.Errorf("create receipt doc: %w", err)
	}

	allComplete := true
	for i, rl := range input.Lines {
		if rl.Quantity <= 0 {
			return nil, domainProc.ErrInvalidQty
		}

		// 3a. FOR UPDATE на строку PO
		line, err := uc.repo.GetLineForUpdate(ctx, tx, rl.POLineID)
		if err != nil {
			return nil, err
		}
		if line.POID != po.ID {
			return nil, domainProc.ErrPOLineNotFound
		}

		remaining := line.Quantity - line.QtyReceived
		if rl.Quantity > remaining {
			return nil, fmt.Errorf("%w: line %d, remaining %.3f, got %.3f",
				domainProc.ErrReceiveExceeds, line.LineNo, remaining, rl.Quantity)
		}

		// 3b. Локация: явная → default продукта → первая активная склада
		locID, err := resolveLocation(ctx, tx, rl.LocationID, line.ProductID, input.WarehouseID)
		if err != nil {
			return nil, err
		}

		lotNumber := rl.LotNumber
		if lotNumber == "" {
			lotNumber = fmt.Sprintf("%s-L%d", po.PONumber, line.LineNo)
		}

		// 4. receipt_line: unit_cost из строки PO
		_, err = tx.ExecContext(ctx, `
			INSERT INTO receipt_lines
				(id, receipt_id, line_no, product_id, quantity, uom_id,
				 lot_number, location_id, unit_cost, po_line_id, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
		`, uuid.New(), receiptID, i+1, line.ProductID, rl.Quantity, line.UOMID,
			lotNumber, locID, line.UnitPrice, line.ID, receivedBy)
		if err != nil {
			return nil, fmt.Errorf("create receipt line: %w", err)
		}

		// 5. qty_received +=
		if err := uc.repo.UpdateLineReceived(ctx, tx, line.ID, rl.Quantity, receivedBy); err != nil {
			return nil, fmt.Errorf("update qty_received: %w", err)
		}

		if line.QtyReceived+rl.Quantity < line.Quantity {
			allComplete = false
		}
	}

	// 6. Статус PO
	newStatus := domainProc.POPartiallyReceived
	if allComplete {
		newStatus = domainProc.POReceived
	}
	if err := uc.repo.UpdateStatus(ctx, tx, po.ID, newStatus, receivedBy); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	uc.logger.Info("PO partially received",
		"po_id", po.ID, "po_number", po.PONumber,
		"receipt_id", receiptID, "new_status", newStatus)

	return &ReceiveResult{
		ReceiptID:     receiptID,
		ReceiptNumber: receiptNumber,
		POStatus:      newStatus,
	}, nil
}

func resolveLocation(
	ctx context.Context, tx domainProc.DBTX,
	explicit *uuid.UUID, productID, warehouseID uuid.UUID,
) (uuid.UUID, error) {
	if explicit != nil {
		return *explicit, nil
	}

	var defLoc sql.NullString
	err := tx.QueryRowContext(ctx,
		`SELECT default_location_id::text FROM products WHERE id = $1`, productID,
	).Scan(&defLoc)
	if err == nil && defLoc.Valid {
		if id, perr := uuid.Parse(defLoc.String); perr == nil {
			return id, nil
		}
	}

	var id uuid.UUID
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM storage_locations
		WHERE warehouse_id = $1 AND is_active = true LIMIT 1
	`, warehouseID).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("resolve location: %w", err)
	}
	return id, nil
}