package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

type InventoryRepository struct{}

func NewInventoryRepository() *InventoryRepository { return &InventoryRepository{} }

// ================================================================
// FEFO: Выборка партий с блокировкой FOR UPDATE
// ================================================================

// GetLotsForFEFO — возвращает годные партии, отсортированные по FEFO,
// и блокирует их строковые блокировки FOR UPDATE до конца транзакции.
//
// ⚠️ КРИТИЧНО: Вызов должен происходить ВНУТРИ серийной транзакции
// (или на уровне изоляции Repeatable Read). Блокировка FOR UPDATE
// предотвращает race condition при параллельном списании.
func (r *InventoryRepository) GetLotsForFEFO(
	ctx context.Context,
	db *sql.DB,
	productID, warehouseID uuid.UUID,
) ([]*inventory.StockLot, error) {
	query := `
		SELECT id, lot_number, product_id, warehouse_id, location_id, uom_id,
		       qty_received, qty_available, qty_reserved,
		       production_date, expiry_date, received_at,
		       supplier_id, supplier_lot, status, quality_certificate,
		       created_at, updated_at, created_by, updated_by
		FROM stock_lots
		WHERE product_id = $1
		  AND warehouse_id = $2
		  AND status = 'active'
		  AND qty_available > 0
		ORDER BY
		    expiry_date ASC NULLS LAST,   -- 1-й приоритет: ближайший срок годности
		    received_at ASC               -- 2-й приоритет: ранее поступивший
		FOR UPDATE                       -- ⚠️ БЛОКИРОВКА ДО КОНЦА ТРАНЗАКЦИИ
	`

	rows, err := db.QueryContext(ctx, query, productID, warehouseID)
	if err != nil {
		return nil, fmt.Errorf("query lots for fefo: %w", err)
	}
	defer rows.Close()

	var lots []*inventory.StockLot
	for rows.Next() {
		var lot inventory.StockLot
		var prodDate, expDate sql.NullTime
		var supplierID sql.NullString
		var supplierLot, qualCert sql.NullString

		if err := rows.Scan(
			&lot.ID, &lot.LotNumber, &lot.ProductID, &lot.WarehouseID, &lot.LocationID,
			&lot.UOMID, &lot.QtyReceived, &lot.QtyAvailable, &lot.QtyReserved,
			&prodDate, &expDate, &lot.ReceivedAt,
			&supplierID, &supplierLot, &lot.Status, &qualCert,
			&lot.CreatedAt, &lot.UpdatedAt, &lot.CreatedBy, &lot.UpdatedBy,
		); err != nil {
			return nil, fmt.Errorf("scan lot: %w", err)
		}

		if prodDate.Valid {
			lot.ProductionDate = &prodDate.Time
		}
		if expDate.Valid {
			lot.ExpiryDate = &expDate.Time
		}
		lot.SupplierLot = supplierLot.String
		lot.QualityCertificate = qualCert.String

		lots = append(lots, &lot)
	}
	return lots, rows.Err()
}

// ================================================================
// Приёмка: создание документа + строк
// ================================================================

func (r *InventoryRepository) CreateReceiptDoc(
	ctx context.Context,
	db *sql.DB,
	doc *inventory.ReceiptDocument,
	lines []inventory.ReceiptLine,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Заголовок документа
	doc.ID = uuid.New()
	doc.DocNumber = generateDocNumber("RCV", db, ctx) // или из sequence
	doc.Status = inventory.DocDraft

	_, err = tx.ExecContext(ctx, `
		INSERT INTO receipt_documents
			(id, doc_number, doc_date, supplier_id, warehouse_id, status,
			 supplier_doc_number, supplier_doc_date, notes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`,
		doc.ID, doc.DocNumber, doc.DocDate, doc.SupplierID, doc.WarehouseID, doc.Status,
		doc.SupplierDocNumber, doc.SupplierDocDate, doc.Notes, doc.CreatedBy, doc.UpdatedBy,
	)
	if err != nil {
		return fmt.Errorf("insert receipt doc: %w", err)
	}

	// 2. Строки
	for i := range lines {
		lines[i].ID = uuid.New()
		lines[i].ReceiptID = doc.ID
		lines[i].LineNo = i + 1
		lines[i].CreatedBy = doc.CreatedBy
		lines[i].UpdatedBy = doc.UpdatedBy

		_, err = tx.ExecContext(ctx, `
			INSERT INTO receipt_lines
				(id, receipt_id, line_no, product_id, quantity, uom_id,
				 lot_number, production_date, expiry_date, location_id, unit_cost, notes,
				 created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		`,
			lines[i].ID, lines[i].ReceiptID, lines[i].LineNo,
			lines[i].ProductID, lines[i].Quantity, lines[i].UOMID,
			lines[i].LotNumber, lines[i].ProductionDate, lines[i].ExpiryDate,
			lines[i].LocationID, lines[i].UnitCost, lines[i].Notes,
			lines[i].CreatedBy, lines[i].UpdatedBy,
		)
		if err != nil {
			return fmt.Errorf("insert receipt line %d: %w", i+1, err)
		}
	}

	return tx.Commit()
}

// ================================================================
// Приёмка: подтверждение → создание партий + движений
// ================================================================

func (r *InventoryRepository) ConfirmReceipt(
	ctx context.Context,
	db *sql.DB,
	docID uuid.UUID,
	confirmedBy string,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем документ (предотвращаем двойное подтверждение)
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM receipt_documents
		WHERE id = $1
		FOR UPDATE
	`, docID).Scan(&status)
	if err != nil {
		if err == sql.ErrNoRows {
			return inventory.ErrDocNotFound
		}
		return fmt.Errorf("lock receipt doc: %w", err)
	}
	if status != string(inventory.DocDraft) {
		return inventory.ErrDocAlreadyConfirmed
	}

	// 2. Обновляем статус
	_, err = tx.ExecContext(ctx, `
		UPDATE receipt_documents SET status = 'confirmed', updated_at = now(), updated_by = $2
		WHERE id = $1
	`, docID, confirmedBy)
	if err != nil {
		return fmt.Errorf("update receipt status: %w", err)
	}

	// 3. Читаем строки
	rows, err := tx.QueryContext(ctx, `
		SELECT rl.id, rl.product_id, rl.quantity, rl.uom_id, rl.lot_number,
		       rl.production_date, rl.expiry_date, rl.location_id, rl.unit_cost,
		       rd.warehouse_id, rd.supplier_id, rd.doc_number
		FROM receipt_lines rl
		JOIN receipt_documents rd ON rd.id = rl.receipt_id
		WHERE rl.receipt_id = $1
		ORDER BY rl.line_no
	`, docID)
	if err != nil {
		return fmt.Errorf("query receipt lines: %w", err)
	}

	type lineData struct {
		ProductID       uuid.UUID
		Quantity        float64
		UOMID           uuid.UUID
		LotNumber       string
		ProductionDate  *time.Time
		ExpiryDate      *time.Time
		LocationID      uuid.UUID
		UnitCost        *float64
		WarehouseID     uuid.UUID
		SupplierID      *uuid.UUID
		DocNumber       string
	}

	var lines []lineData
	for rows.Next() {
		var ld lineData
		var prodDate, expDate sql.NullTime
		var unitCost sql.NullFloat64
		var supplierID sql.NullString

		if err := rows.Scan(
			&ld.ProductID, &ld.Quantity, &ld.UOMID, &ld.LotNumber,
			&prodDate, &expDate, &ld.LocationID, &unitCost,
			&ld.WarehouseID, &supplierID, &ld.DocNumber,
		); err != nil {
			rows.Close()
			return fmt.Errorf("scan receipt line: %w", err)
		}
		if prodDate.Valid {
			ld.ProductionDate = &prodDate.Time
		}
		if expDate.Valid {
			ld.ExpiryDate = &expDate.Time
		}
		if unitCost.Valid {
			ld.UnitCost = &unitCost.Float64
		}
		if supplierID.Valid {
			sid, _ := uuid.Parse(supplierID.String)
			ld.SupplierID = &sid
		}
		lines = append(lines, ld)
	}
	rows.Close()

	// 4. Для каждой строки: создать партию + записать движение
	for _, ld := range lines {
		lotID := uuid.New()

		// Создаём партию
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_lots
				(id, lot_number, product_id, warehouse_id, location_id, uom_id,
				 qty_received, qty_available, qty_reserved,
				 production_date, expiry_date, received_at,
				 supplier_id, status, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7, 0, $8, $9, now(), $10, 'active', $11, $11)
		`,
			lotID, ld.LotNumber, ld.ProductID, ld.WarehouseID, ld.LocationID, ld.UOMID,
			ld.Quantity, ld.ProductionDate, ld.ExpiryDate, ld.SupplierID, confirmedBy,
		)
		if err != nil {
			return fmt.Errorf("create lot %s: %w", ld.LotNumber, err)
		}

		// Записываем движение (триггер обновит balance и lot)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_movements
				(movement_type, product_id, lot_id, to_warehouse_id, to_location_id,
				 quantity, uom_id, doc_type, doc_id, doc_number, unit_cost, created_by)
			VALUES ('receipt', $1, $2, $3, $4, $5, $6, 'receipt', $7, $8, $9, $10)
		`,
			ld.ProductID, lotID, ld.WarehouseID, ld.LocationID,
			ld.Quantity, ld.UOMID, docID, ld.DocNumber, ld.UnitCost, confirmedBy,
		)
		if err != nil {
			return fmt.Errorf("insert receipt movement: %w", err)
		}
	}

	return tx.Commit()
}

// ================================================================
// Списание: подтверждение с FEFO-аллокацией
// ⚠️ КРИТИЧЕСКАЯ ОПЕРАЦИЯ — блокировки + атомарность
// ================================================================

func (r *InventoryRepository) ConfirmIssue(
	ctx context.Context,
	db *sql.DB,
	docID uuid.UUID,
	allocations []inventory.FEFOAllocation,
	confirmedBy string,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead, // ⚠️ Repeatable Read для консистентности FEFO
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем документ
	var status, docNumber string
	var warehouseID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		SELECT status, doc_number, warehouse_id
		FROM issue_documents WHERE id = $1 FOR UPDATE
	`, docID).Scan(&status, &docNumber, &warehouseID)
	if err != nil {
		if err == sql.ErrNoRows {
			return inventory.ErrDocNotFound
		}
		return fmt.Errorf("lock issue doc: %w", err)
	}
	if status != string(inventory.DocDraft) {
		return inventory.ErrDocAlreadyConfirmed
	}

	// 2. Для каждой аллокации: блокируем партию FOR UPDATE и проверяем остаток
	for _, alloc := range allocations {
		var qtyAvailable float64
		var lotStatus string

		// ⚠️ FOR UPDATE — предотвращает параллельное списание с одной партии
		err = tx.QueryRowContext(ctx, `
			SELECT qty_available, status
			FROM stock_lots
			WHERE id = $1 AND warehouse_id = $2
			FOR UPDATE
		`, alloc.LotID, warehouseID).Scan(&qtyAvailable, &lotStatus)
		if err != nil {
			if err == sql.ErrNoRows {
				return inventory.ErrLotNotFound
			}
			return fmt.Errorf("lock lot: %w", err)
		}

		// Проверка статуса партии
		if lotStatus != string(inventory.LotActive) {
			return fmt.Errorf("%w: lot %s status=%s", inventory.ErrLotBlocked, alloc.LotID, lotStatus)
		}

		// Проверка достаточности остатка
		if qtyAvailable < alloc.Quantity {
			return fmt.Errorf(
				"%w: lot %s has %.3f available, need %.3f",
				inventory.ErrInsufficientStock, alloc.LotID, qtyAvailable, alloc.Quantity,
			)
		}

		// 3. Записываем движение (триггер обновит lot.qty_available и balance)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_movements
				(movement_type, product_id, lot_id,
				 from_warehouse_id, from_location_id,
				 quantity, uom_id, doc_type, doc_id, doc_number, created_by)
			VALUES ('issue', $1, $2, $3,
			        (SELECT location_id FROM stock_lots WHERE id = $2),
			        $4, $5, 'issue', $6, $7, $8)
		`,
			alloc.ProductID, alloc.LotID, warehouseID,
			alloc.Quantity, alloc.UOMID, docID, docNumber, confirmedBy,
		)
		if err != nil {
			return fmt.Errorf("insert issue movement: %w", err)
		}
	}

	// 4. Обновляем статус документа
	_, err = tx.ExecContext(ctx, `
		UPDATE issue_documents SET status = 'confirmed', updated_at = now(), updated_by = $2
		WHERE id = $1
	`, docID, confirmedBy)
	if err != nil {
		return fmt.Errorf("update issue status: %w", err)
	}

	return tx.Commit()
}

// ================================================================
// Перемещение: подтверждение
// ================================================================

func (r *InventoryRepository) ConfirmTransfer(
	ctx context.Context,
	db *sql.DB,
	docID uuid.UUID,
	confirmedBy string,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем документ
	var status, docNumber string
	var fromWH, toWH uuid.UUID
	err = tx.QueryRowContext(ctx, `
		SELECT status, doc_number, from_warehouse_id, to_warehouse_id
		FROM transfer_documents WHERE id = $1 FOR UPDATE
	`, docID).Scan(&status, &docNumber, &fromWH, &toWH)
	if err != nil {
		if err == sql.ErrNoRows {
			return inventory.ErrDocNotFound
		}
		return fmt.Errorf("lock transfer doc: %w", err)
	}
	if status != string(inventory.DocDraft) {
		return inventory.ErrDocAlreadyConfirmed
	}

	// 2. Читаем строки перемещения
	rows, err := tx.QueryContext(ctx, `
		SELECT tl.product_id, tl.lot_id, tl.quantity, tl.uom_id,
		       tl.from_location_id, tl.to_location_id
		FROM transfer_lines tl
		WHERE tl.transfer_id = $1
		ORDER BY tl.line_no
	`, docID)
	if err != nil {
		return fmt.Errorf("query transfer lines: %w", err)
	}

	type tLine struct {
		ProductID     uuid.UUID
		LotID         uuid.UUID
		Quantity      float64
		UOMID         uuid.UUID
		FromLocation  uuid.UUID
		ToLocation    uuid.UUID
	}
	var lines []tLine
	for rows.Next() {
		var l tLine
		if err := rows.Scan(&l.ProductID, &l.LotID, &l.Quantity, &l.UOMID,
			&l.FromLocation, &l.ToLocation); err != nil {
			rows.Close()
			return fmt.Errorf("scan transfer line: %w", err)
		}
		lines = append(lines, l)
	}
	rows.Close()

	// 3. Для каждой строки: блокируем партию, проверяем остаток,
	//    создаём движение transfer_out + новую партию в целевой локации + transfer_in
	for _, l := range lines {
		// Блокируем исходную партию
		var qtyAvail float64
		var lotStatus, lotNumber string
		var prodID uuid.UUID
		var prodDate, expDate sql.NullTime
		var supplierID sql.NullString

		err = tx.QueryRowContext(ctx, `
			SELECT qty_available, status, lot_number, product_id,
			       production_date, expiry_date, supplier_id
			FROM stock_lots WHERE id = $1 FOR UPDATE
		`, l.LotID).Scan(&qtyAvail, &lotStatus, &lotNumber, &prodID,
			&prodDate, &expDate, &supplierID)
		if err != nil {
			return fmt.Errorf("lock source lot: %w", err)
		}
		if lotStatus != string(inventory.LotActive) {
			return fmt.Errorf("%w: lot %s", inventory.ErrLotBlocked, l.LotID)
		}
		if qtyAvail < l.Quantity {
			return fmt.Errorf("%w: lot %s has %.3f, need %.3f",
				inventory.ErrInsufficientStock, l.LotID, qtyAvail, l.Quantity)
		}

		// Движение: transfer_out (триггер уменьшит lot + balance)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_movements
				(movement_type, product_id, lot_id,
				 from_warehouse_id, from_location_id,
				 quantity, uom_id, doc_type, doc_id, doc_number, created_by)
			VALUES ('transfer_out', $1, $2, $3, $4, $5, $6, 'transfer', $7, $8, $9)
		`, l.ProductID, l.LotID, fromWH, l.FromLocation,
			l.Quantity, l.UOMID, docID, docNumber, confirmedBy)
		if err != nil {
			return fmt.Errorf("insert transfer_out movement: %w", err)
		}

		// Создаём новую партию в целевой локации (или находим существующую)
		newLotID := uuid.New()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_lots
				(id, lot_number, product_id, warehouse_id, location_id, uom_id,
				 qty_received, qty_available, qty_reserved,
				 production_date, expiry_date, received_at, supplier_id, status,
				 created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7, 0, $8, $9, now(), $10, 'active', $11, $11)
			ON CONFLICT (lot_number, warehouse_id, location_id) DO UPDATE
			SET qty_available = stock_lots.qty_available + EXCLUDED.qty_available,
			    updated_at = now()
			RETURNING id
		`, newLotID, lotNumber, prodID, toWH, l.ToLocation, l.UOMID,
			l.Quantity, prodDate, expDate, supplierID, confirmedBy)
		if err != nil {
			return fmt.Errorf("upsert target lot: %w", err)
		}

		// Движение: transfer_in (триггер увеличит lot + balance)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO stock_movements
				(movement_type, product_id, lot_id,
				 to_warehouse_id, to_location_id,
				 quantity, uom_id, doc_type, doc_id, doc_number, created_by)
			VALUES ('transfer_in', $1, $2, $3, $4, $5, $6, 'transfer', $7, $8, $9)
		`, prodID, newLotID, toWH, l.ToLocation,
			l.Quantity, l.UOMID, docID, docNumber, confirmedBy)
		if err != nil {
			return fmt.Errorf("insert transfer_in movement: %w", err)
		}
	}

	// 4. Обновляем статус
	_, err = tx.ExecContext(ctx, `
		UPDATE transfer_documents SET status = 'confirmed', updated_at = now(), updated_by = $2
		WHERE id = $1
	`, docID, confirmedBy)
	if err != nil {
		return fmt.Errorf("update transfer status: %w", err)
	}

	return tx.Commit()
}

// ================================================================
// Остатки: получение
// ================================================================

func (r *InventoryRepository) ListBalances(
	ctx context.Context,
	db *sql.DB,
	f inventory.BalanceFilter,
) ([]*inventory.StockBalance, error) {
	var conditions []string
	var args []any
	idx := 1

	if f.WarehouseID != nil {
		conditions = append(conditions, fmt.Sprintf("warehouse_id = $%d", idx))
		args = append(args, *f.WarehouseID)
		idx++
	}
	if f.LocationID != nil {
		conditions = append(conditions, fmt.Sprintf("location_id = $%d", idx))
		args = append(args, *f.LocationID)
		idx++
	}
	if f.ProductID != nil {
		conditions = append(conditions, fmt.Sprintf("product_id = $%d", idx))
		args = append(args, *f.ProductID)
		idx++
	}
	if f.OnlyPositive {
		conditions = append(conditions, "qty_available > 0")
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	limit := f.Limit
	if limit == 0 || limit > 200 {
		limit = 100
	}

	query := fmt.Sprintf(`
		SELECT b.id, b.product_id, b.warehouse_id, b.location_id, b.uom_id,
		       b.qty_on_hand, b.qty_reserved, b.qty_available, b.last_movement_at,
		       p.sku, p.name, p.barcode,
		       w.code, w.name,
		       sl.code
		FROM stock_balances b
		JOIN products p ON p.id = b.product_id
		JOIN warehouses w ON w.id = b.warehouse_id
		JOIN storage_locations sl ON sl.id = b.location_id
		%s
		ORDER BY p.name ASC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, limit, f.Offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query balances: %w", err)
	}
	defer rows.Close()

	var balances []*inventory.StockBalance
	for rows.Next() {
		var b inventory.StockBalance
		var lastMov sql.NullTime
		var sku, pName, wCode, wName, slCode string
		var barcode sql.NullString

		if err := rows.Scan(
			&b.ID, &b.ProductID, &b.WarehouseID, &b.LocationID, &b.UOMID,
			&b.QtyOnHand, &b.QtyReserved, &b.QtyAvailable, &lastMov,
			&sku, &pName, &barcode, &wCode, &wName, &slCode,
		); err != nil {
			return nil, fmt.Errorf("scan balance: %w", err)
		}
		if lastMov.Valid {
			b.LastMovementAt = &lastMov.Time
		}
		balances = append(balances, &b)
	}
	return balances, rows.Err()
}
