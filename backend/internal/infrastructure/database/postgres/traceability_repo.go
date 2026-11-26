package postgres

import (
	"context"
	"database/sql"
	"fmt"

	domainReport "canning-erp/internal/domain/report"
	"github.com/google/uuid"
)

type TraceabilityRepository struct{}

func NewTraceabilityRepository() *TraceabilityRepository { return &TraceabilityRepository{} }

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
	return scanForwardNodes(rows)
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
	return scanBackwardNodes(rows)
}

// GetLotInfo — базовая информация о партии (включая остаток)
func (r *TraceabilityRepository) GetLotInfo(
	ctx context.Context, db *sql.DB, lotID uuid.UUID,
) (*domainReport.TraceNode, error) {
	var n domainReport.TraceNode
	var qtyAvail sql.NullFloat64

	err := db.QueryRowContext(ctx, `
		SELECT l.id, l.lot_number, p.sku, p.name, p.product_type::text,
		       l.qty_available
		FROM stock_lots l
		JOIN products p ON p.id = l.product_id
		WHERE l.id = $1
	`, lotID).Scan(&n.LotID, &n.LotNumber, &n.SKU, &n.ProductName,
		&n.ProductType, &qtyAvail)
	if err != nil {
		return nil, fmt.Errorf("get lot info: %w", err)
	}
	if qtyAvail.Valid {
		n.QtyAvailable = &qtyAvail.Float64
	}
	return &n, nil
}

func scanForwardNodes(rows *sql.Rows) ([]*domainReport.TraceNode, error) {
	var nodes []*domainReport.TraceNode
	for rows.Next() {
		var n domainReport.TraceNode
		var orderNumber, orderID, customerEmail, issueDoc sql.NullString
		var shippedQty sql.NullFloat64
		var shippedDate sql.NullTime

		if err := rows.Scan(
			&n.LotID, &n.LotNumber, &n.ProductID, &n.SKU, &n.ProductName,
			&n.ProductType, &n.Depth, &orderNumber, &orderID,
			&n.ShippedToCustomer, &customerEmail, &issueDoc,
			&shippedQty, &shippedDate,
		); err != nil {
			return nil, fmt.Errorf("scan forward node: %w", err)
		}
		n.OrderNumber = orderNumber.String
		if orderID.Valid {
			id, _ := uuid.Parse(orderID.String)
			n.OrderID = &id
		}
		n.CustomerEmail = customerEmail.String
		n.IssueDocNumber = issueDoc.String
		if shippedQty.Valid {
			n.ShippedQty = &shippedQty.Float64
		}
		if shippedDate.Valid {
			n.ShippedDate = &shippedDate.Time
		}
		nodes = append(nodes, &n)
	}
	return nodes, rows.Err()
}

func scanBackwardNodes(rows *sql.Rows) ([]*domainReport.TraceNode, error) {
	var nodes []*domainReport.TraceNode
	for rows.Next() {
		var n domainReport.TraceNode
		var orderNumber, orderID sql.NullString
		var supplierName, supEmail, supLot, cert sql.NullString
		var receivedAt sql.NullTime

		if err := rows.Scan(
			&n.LotID, &n.LotNumber, &n.ProductID, &n.SKU, &n.ProductName,
			&n.ProductType, &n.Depth, &orderNumber, &orderID,
			&supplierName, &supEmail, &supLot,
			&cert, &receivedAt,
		); err != nil {
			return nil, fmt.Errorf("scan backward node: %w", err)
		}
		n.OrderNumber = orderNumber.String
		if orderID.Valid {
			id, _ := uuid.Parse(orderID.String)
			n.OrderID = &id
		}
		n.SupplierName = supplierName.String
		n.SupplierEmail = supEmail.String
		n.SupplierLot = supLot.String
		n.QualityCertificate = cert.String
		if receivedAt.Valid {
			n.ReceivedAt = &receivedAt.Time
		}
		nodes = append(nodes, &n)
	}
	return nodes, rows.Err()
}
