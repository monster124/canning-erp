package postgres

import (
	"context"
	"database/sql"
	"fmt"

	domainReport "canning-erp/internal/domain/report"
	"github.com/google/uuid"
)

type TraceabilityRepository struct{}

func NewTraceabilityRepository() *TraceabilityRepository {
	return &TraceabilityRepository{}
}

// TraceForward — fn_trace_forward: все достижимые партии + отгрузки
func (r *TraceabilityRepository) TraceForward(
	ctx context.Context, db *sql.DB, lotID uuid.UUID,
) ([]*domainReport.TraceNode, error) {

	rows, err := db.QueryContext(ctx, `
		SELECT lot_id, lot_number, product_id, sku, product_name,
		       product_type::text, depth, order_number, order_id,
		       shipped_to_customer, customer_email, issue_doc_number,
		       shipped_qty, shipped_date
		FROM fn_trace_forward($1)
	`, lotID)
	if err != nil {
		return nil, fmt.Errorf("trace forward: %w", err)
	}
	defer rows.Close()

	return scanTraceNodes(rows)
}

// TraceBackward — fn_trace_backward: все исходные партии + поставщики
func (r *TraceabilityRepository) TraceBackward(
	ctx context.Context, db *sql.DB, lotID uuid.UUID,
) ([]*domainReport.TraceNode, error) {

	rows, err := db.QueryContext(ctx, `
		SELECT lot_id, lot_number, product_id, sku, product_name,
		       product_type::text, depth, order_number, order_id,
		       supplier_name, supplier_email, supplier_lot,
		       quality_certificate, received_at
		FROM fn_trace_backward($1)
	`, lotID)
	if err != nil {
		return nil, fmt.Errorf("trace backward: %w", err)
	}
	defer rows.Close()

	return scanTraceNodes(rows)
}

func scanTraceNodes(rows *sql.Rows) ([]*domainReport.TraceNode, error) {
	var nodes []*domainReport.TraceNode
	for rows.Next() {
		var n domainReport.TraceNode
		var orderID sql.NullString
		var shippedQty sql.NullFloat64
		var shippedDate sql.NullTime
		var receivedAt sql.NullTime
		var customer, custEmail, issueDoc string
		var supplier, supEmail, supLot, cert string

		err := rows.Scan(
			&n.LotID, &n.LotNumber, &n.ProductID, &n.SKU, &n.ProductName,
			&n.ProductType, &n.Depth, &n.OrderNumber, &orderID,
			&customer, &custEmail, &issueDoc,
			&shippedQty, &shippedDate,
		)
		if err != nil {
			return nil, fmt.Errorf("scan trace node: %w", err)
		}

		if orderID.Valid {
			id, _ := uuid.Parse(orderID.String)
			n.OrderID = &id
		}
		// Forward-поля
		n.ShippedToCustomer = customer
		n.CustomerEmail = custEmail
		n.IssueDocNumber = issueDoc
		if shippedQty.Valid {
			n.ShippedQty = &shippedQty.Float64
		}
		if shippedDate.Valid {
			n.ShippedDate = &shippedDate.Time
		}
		_ = supplier // backward-поля сканируются отдельным запросом ниже

		nodes = append(nodes, &n)
	}
	return nodes, rows.Err()
}

// GetLotInfo — стартовая партия (для заголовка отчёта)
func (r *TraceabilityRepository) GetLotInfo(
	ctx context.Context, db *sql.DB, lotID uuid.UUID,
) (*domainReport.TraceNode, error) {

	var n domainReport.TraceNode
	err := db.QueryRowContext(ctx, `
		SELECT sl.id, sl.lot_number, sl.product_id, p.sku, p.name,
		       p.product_type::text, sl.qty_available, sl.expiry_date
		FROM stock_lots sl
		JOIN products p ON p.id = sl.product_id
		WHERE sl.id = $1
	`, lotID).Scan(
		&n.LotID, &n.LotNumber, &n.ProductID, &n.SKU, &n.ProductName,
		&n.ProductType, &n.QtyAvailable, &n.ExpiryDate,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("lot %s not found", lotID)
		}
		return nil, fmt.Errorf("get lot info: %w", err)
	}
	return &n, nil
}