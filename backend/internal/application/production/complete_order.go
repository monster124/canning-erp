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

type CompleteOrderUseCase struct {
	repo   domainProd.Repository
	logger *slog.Logger
	timeout time.Duration
}

func NewCompleteOrderUseCase(repo domainProd.Repository, logger *slog.Logger) *CompleteOrderUseCase {
	return &CompleteOrderUseCase{
		repo:    repo,
		logger:  logger,
		timeout: 30 * time.Second,
	}
}

// CompleteOrder — переход quality_check → completed
//
// Действия:
//   1. Проверка перехода
//   2. Проверка: все QC pass / conditional
//   3. Оприходование готовой продукции (production_in movement)
//   4. Обновление actual_qty / scrap_qty
//   5. Смена статуса → completed
func (uc *CompleteOrderUseCase) CompleteOrder(
	ctx context.Context,
	db *sql.DB,
	orderID uuid.UUID,
	actualQty, scrapQty float64,
	completedBy string,
) error {

	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем заказ
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT status::text FROM production_orders WHERE id = $1 FOR UPDATE
	`, orderID).Scan(&status)
	if err != nil {
		return fmt.Errorf("lock order: %w", err)
	}

	if domainProd.OrderStatus(status) != domainProd.StatusQualityCheck {
		return fmt.Errorf("%w: %s → completed",
			domainProd.ErrInvalidTransition, status)
	}

	// 2. Проверка QC
	qcs, err := uc.repo.GetQCsByOrder(ctx, db, orderID)
	if err != nil {
		return fmt.Errorf("get qcs: %w", err)
	}

	for _, qc := range qcs {
		if qc.Result == domainProd.QCFail {
			return fmt.Errorf("%w: check '%s' failed", domainProd.ErrQCFailBlocked, qc.Name)
		}
	}

	// 3. Оприходование готовой продукции
	var productID uuid.UUID
	var uomID uuid.UUID
	var plannedQty float64
	err = tx.QueryRowContext(ctx, `
		SELECT product_id, uom_id, planned_qty FROM production_orders WHERE id = $1
	`, orderID).Scan(&productID, &uomID, &plannedQty)
	if err != nil {
		return fmt.Errorf("get order details: %w", err)
	}

	// Получаем склад готовой продукции
	var finishedWHID uuid.UUID
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM warehouses WHERE warehouse_type = 'finished_goods' AND is_active = true LIMIT 1`,
	).Scan(&finishedWHID)
	if err != nil {
		return fmt.Errorf("get finished goods warehouse: %w", err)
	}

	// Получаем локацию по умолчанию для продукта
	var defaultLocID uuid.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT default_location_id::text FROM products WHERE id = $1`, productID,
	).Scan(&defaultLocID)
	if err != nil || !defaultLocID.Valid {
		// Берём первую активную локацию на складе ГП
		err = tx.QueryRowContext(ctx,
			`SELECT id FROM storage_locations WHERE warehouse_id = $1 AND is_active = true LIMIT 1`,
			finishedWHID,
		).Scan(&defaultLocID)
		if err != nil {
			return fmt.Errorf("get target location: %w", err)
		}
	}
	targetLocID, _ := uuid.Parse(defaultLocID.String)

	// Создаём партию готовой продукции
	lotID := uuid.New()
	lotNumber := fmt.Sprintf("FG-%s", orderID.String()[:8])
	productionDate := time.Now()

	// Вычисляем expiry_date
	var shelfLife sql.NullInt64
	_ = tx.QueryRowContext(ctx,
		`SELECT shelf_life_days FROM products WHERE id = $1`, productID,
	).Scan(&shelfLife)

	var expiryDate *time.Time
	if shelfLife.Valid && shelfLife.Int64 > 0 {
		exp := productionDate.AddDate(0, 0, int(shelfLife.Int64))
		expiryDate = &exp
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO stock_lots
			(id, lot_number, product_id, warehouse_id, location_id, uom_id,
			 qty_received, qty_available, qty_reserved,
			 production_date, expiry_date, received_at, status,
			 production_order_id, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7, 0, $8, $9, now(), 'active', $10, $11, $11)
	`,
		lotID, lotNumber, productID, finishedWHID, targetLocID, uomID,
		actualQty, productionDate, expiryDate, orderID, completedBy,
	)
	if err != nil {
		return fmt.Errorf("create finished goods lot: %w", err)
	}

	// Движение: production_in (триггер обновит balance)
	receiptDocID := uuid.New()
	receiptDocNumber := fmt.Sprintf("RCV-PROD-%s", orderID.String()[:8])

	_, err = tx.ExecContext(ctx, `
		INSERT INTO receipt_documents
			(id, doc_number, doc_date, warehouse_id, status, notes, created_by, updated_by)
		VALUES ($1, $2, CURRENT_DATE, $3, 'confirmed', $4, $5, $5)
	`, receiptDocID, receiptDocNumber, finishedWHID,
		fmt.Sprintf("Auto: production order %s completion", orderID), completedBy)
	if err != nil {
		return fmt.Errorf("create receipt doc: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO stock_movements
			(movement_type, product_id, lot_id, to_warehouse_id, to_location_id,
			 quantity, uom_id, doc_type, doc_id, doc_number, created_by)
		VALUES ('production_in', $1, $2, $3, $4, $5, $6, 'receipt', $7, $8, $9)
	`, productID, lotID, finishedWHID, targetLocID,
		actualQty, uomID, receiptDocID, receiptDocNumber, completedBy)
	if err != nil {
		return fmt.Errorf("insert production_in movement: %w", err)
	}

	// 4. Обновление заказа
	_, err = tx.ExecContext(ctx, `
		UPDATE production_orders
		SET status = 'completed',
		    actual_qty = $2,
		    scrap_qty = $3,
		    actual_end_date = CURRENT_DATE,
		    receipt_doc_id = $4,
		    updated_at = now(),
		    updated_by = $5
		WHERE id = $1
	`, orderID, actualQty, scrapQty, receiptDocID, completedBy)
	if err != nil {
		return fmt.Errorf("update order: %w", err)
	}

	// 5. Обновление партии
	_, err = tx.ExecContext(ctx, `
		UPDATE production_batches
		SET status = 'completed',
		    actual_qty = $2,
		    scrap_qty = $3,
		    updated_at = now(),
		    updated_by = $4
		WHERE order_id = $1
	`, orderID, actualQty, scrapQty, completedBy)
	if err != nil {
		return fmt.Errorf("update batch: %w", err)
	}

	// 6. Запись события
	_ = uc.repo.RecordEvent(ctx, tx, orderID,
		domainProd.StatusQualityCheck, domainProd.StatusCompleted,
		"complete", completedBy, map[string]any{
			"actual_qty":      actualQty,
			"scrap_qty":       scrapQty,
			"yield_pct":       (actualQty / plannedQty) * 100,
			"finished_lot_id": lotID,
		})

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("order completed",
		"order_id", orderID,
		"actual_qty", actualQty,
		"scrap_qty", scrapQty,
		"yield_pct", fmt.Sprintf("%.1f%%", (actualQty/plannedQty)*100),
		"finished_lot_id", lotID,
	)

	return nil
}