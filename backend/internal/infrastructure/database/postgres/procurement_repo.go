package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"canning-erp/internal/domain/procurement"
	"github.com/google/uuid"
)

type ProcurementRepository struct{}

func NewProcurementRepository() *ProcurementRepository { return &ProcurementRepository{} }

const poCols = `
	po.id, po.po_number, po.supplier_id, po.status, po.expected_date,
	po.mrp_recommendation_id, po.currency, po.total_value, po.notes,
	po.created_at, po.updated_at, po.created_by, po.updated_by
`

type poRowScanner interface{ Scan(dest ...any) error }

func scanPO(row poRowScanner) (*procurement.PurchaseOrder, error) {
	var po procurement.PurchaseOrder
	var expectedDate sql.NullTime
	var mrpRec sql.NullString

	err := row.Scan(
		&po.ID, &po.PONumber, &po.SupplierID, &po.Status, &expectedDate,
		&mrpRec, &po.Currency, &po.TotalValue, &po.Notes,
		&po.CreatedAt, &po.UpdatedAt, &po.CreatedBy, &po.UpdatedBy,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, procurement.ErrPONotFound
		}
		return nil, err
	}
	if expectedDate.Valid {
		po.ExpectedDate = &expectedDate.Time
	}
	if mrpRec.Valid {
		id, _ := uuid.Parse(mrpRec.String)
		po.MRPRecommendationID = &id
	}
	return &po, nil
}

func (r *ProcurementRepository) CreatePO(
	ctx context.Context, tx procurement.DBTX,
	po *procurement.PurchaseOrder, lines []procurement.PurchaseOrderLine,
) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO purchase_orders
			(id, po_number, supplier_id, status, expected_date, mrp_recommendation_id,
			 currency, total_value, notes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
	`, po.ID, po.PONumber, po.SupplierID, po.Status, po.ExpectedDate,
		po.MRPRecommendationID, po.Currency, po.TotalValue, po.Notes, po.CreatedBy)
	_ = receivedAt
        _ = supEmail
        _ = supLot
	if err != nil {
		return fmt.Errorf("insert po: %w", err)
	}

	for i := range lines {
		lines[i].ID = uuid.New()
		lines[i].POID = po.ID
		lines[i].LineNo = i + 1
		lines[i].CreatedBy = po.CreatedBy
		lines[i].UpdatedBy = po.CreatedBy

		_, err = tx.ExecContext(ctx, `
			INSERT INTO purchase_order_lines
				(id, po_id, line_no, product_id, quantity, uom_id,
				 qty_received, unit_price, currency, notes, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8, $9, $10, $10)
		`, lines[i].ID, lines[i].POID, lines[i].LineNo, lines[i].ProductID,
			lines[i].Quantity, lines[i].UOMID, lines[i].UnitPrice,
			lines[i].Currency, nullableString(lines[i].Notes), lines[i].CreatedBy)
		if err != nil {
			return fmt.Errorf("insert po line %d: %w", i+1, err)
		}
	}
	return nil
}

func (r *ProcurementRepository) GetPOByID(
	ctx context.Context, db procurement.DBTX, id uuid.UUID,
) (*procurement.PurchaseOrder, error) {
	return scanPO(db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT %s FROM purchase_orders po WHERE po.id = $1`, poCols), id))
}

func (r *ProcurementRepository) GetPOByIDForUpdate(
	ctx context.Context, tx procurement.DBTX, id uuid.UUID,
) (*procurement.PurchaseOrder, error) {
	return scanPO(tx.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT %s FROM purchase_orders po WHERE po.id = $1 FOR UPDATE`, poCols), id))
}

func (r *ProcurementRepository) GetLinesWithProduct(
	ctx context.Context, db procurement.DBTX, poID uuid.UUID,
) ([]procurement.LineWithProduct, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT pol.id, pol.po_id, pol.line_no, pol.product_id, pol.quantity,
		       pol.uom_id, pol.qty_received, pol.unit_price, pol.currency, pol.notes,
		       p.sku, p.name, u.symbol, s.name
		FROM purchase_order_lines pol
		JOIN products p  ON p.id = pol.product_id
		JOIN uom_units u ON u.id = pol.uom_id
		LEFT JOIN suppliers s ON s.id = (SELECT supplier_id FROM purchase_orders WHERE id = pol.po_id)
		WHERE pol.po_id = $1
		ORDER BY pol.line_no
	`, poID)
	if err != nil {
		return nil, fmt.Errorf("get po lines: %w", err)
	}
	defer rows.Close()

	var lines []procurement.LineWithProduct
	for rows.Next() {
		var l procurement.LineWithProduct
		var notes sql.NullString
		var supplierName sql.NullString
		if err := rows.Scan(
			&l.ID, &l.POID, &l.LineNo, &l.ProductID, &l.Quantity,
			&l.UOMID, &l.QtyReceived, &l.UnitPrice, &l.Currency, &notes,
			&l.ProductSKU, &l.ProductName, &l.UOMSymbol, &supplierName,
		); err != nil {
			return nil, err
		}
		l.Notes = notes.String
		l.SupplierName = supplierName.String
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

func (r *ProcurementRepository) GetLineForUpdate(
	ctx context.Context, tx procurement.DBTX, lineID uuid.UUID,
) (*procurement.PurchaseOrderLine, error) {
	var l procurement.PurchaseOrderLine
	err := tx.QueryRowContext(ctx, `
		SELECT id, po_id, line_no, product_id, quantity, uom_id,
		       qty_received, unit_price, currency, notes
		FROM purchase_order_lines WHERE id = $1 FOR UPDATE
	`, lineID).Scan(
		&l.ID, &l.POID, &l.LineNo, &l.ProductID, &l.Quantity, &l.UOMID,
		&l.QtyReceived, &l.UnitPrice, &l.Currency, &l.Notes,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, procurement.ErrPOLineNotFound
		}
		return nil, err
	}
	return &l, nil
}

func (r *ProcurementRepository) UpdateStatus(
	ctx context.Context, tx procurement.DBTX, poID uuid.UUID,
	status procurement.POStatus, updatedBy string,
) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE purchase_orders SET status = $2, updated_at = now(), updated_by = $3
		WHERE id = $1
	`, poID, status, updatedBy)
	return err
}

func (r *ProcurementRepository) UpdateLineReceived(
	ctx context.Context, tx procurement.DBTX, lineID uuid.UUID,
	deltaQty float64, updatedBy string,
) error {
	// qty_received <= quantity гарантируется CHECK-констрейнтом;
	// конфликт → ошибка транзакции целиком
	_, err := tx.ExecContext(ctx, `
		UPDATE purchase_order_lines
		SET qty_received = qty_received + $2, updated_at = now(), updated_by = $3
		WHERE id = $1
	`, lineID, deltaQty, updatedBy)
	return err
}

func (r *ProcurementRepository) ListPOs(
	ctx context.Context, db *sql.DB, f procurement.POFilter,
) ([]*procurement.PurchaseOrder, int, error) {
	var conditions []string
	var args []any
	idx := 1

	if f.Status != nil {
		conditions = append(conditions, fmt.Sprintf("po.status = $%d", idx))
		args = append(args, *f.Status)
		idx++
	}
	if f.SupplierID != nil {
		conditions = append(conditions, fmt.Sprintf("po.supplier_id = $%d", idx))
		args = append(args, *f.SupplierID)
		idx++
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	if err := db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT count(*) FROM purchase_orders po %s`, where), args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit, offset := normalizePage(f.Limit, f.Offset)
	query := fmt.Sprintf(`
		SELECT %s, s.name AS supplier_name
		FROM purchase_orders po
		JOIN suppliers s ON s.id = po.supplier_id
		%s
		ORDER BY po.created_at DESC
		LIMIT $%d OFFSET $%d
	`, poCols, where, idx, idx+1)
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var pos []*procurement.PurchaseOrder
	for rows.Next() {
		po, err := scanPO(rows)
		if err != nil {
			return nil, 0, err
		}
		pos = append(pos, po)
	}
	return pos, total, rows.Err()
}

func (r *ProcurementRepository) HasActiveReceipts(
	ctx context.Context, tx procurement.DBTX, poID uuid.UUID,
) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM receipt_documents
			WHERE purchase_order_id = $1 AND status != 'cancelled'
		)
	`, poID).Scan(&exists)
	return exists, err
}
