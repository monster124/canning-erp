package report

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

// TraceDirection — направление трассировки
type TraceDirection string

const (
	TraceForward  TraceDirection = "forward"  // сырьё → ГП → клиенты
	TraceBackward TraceDirection = "backward" // ГП → сырьё → поставщики
)

// TraceNode — узел дерева трассировки
type TraceNode struct {
	LotID        uuid.UUID  `json:"lot_id"`
	LotNumber    string     `json:"lot_number"`
	ProductID    uuid.UUID  `json:"product_id"`
	SKU          string     `json:"sku"`
	ProductName  string     `json:"product_name"`
	ProductType  string     `json:"product_type"`
	Depth        int        `json:"depth"`
	OrderNumber  string     `json:"order_number"`
	OrderID      *uuid.UUID `json:"order_id"`

	// Forward: кому отгружено
	ShippedToCustomer string     `json:"shipped_to_customer,omitempty"`
	CustomerEmail     string     `json:"customer_email,omitempty"`
	IssueDocNumber    string     `json:"issue_doc_number,omitempty"`
	ShippedQty        *float64   `json:"shipped_qty,omitempty"`
	ShippedDate       *time.Time `json:"shipped_date,omitempty"`

	// Backward: кто поставил
	SupplierName        string     `json:"supplier_name,omitempty"`
	SupplierEmail       string     `json:"supplier_email,omitempty"`
	SupplierLot         string     `json:"supplier_lot,omitempty"`
	QualityCertificate  string     `json:"quality_certificate,omitempty"`
	ReceivedAt          *time.Time `json:"received_at,omitempty"`
	QtyAvailable *float64 `json:"qty_available,omitempty"`

	// Дочерние узлы (дерево)
	Children []*TraceNode `json:"children,omitempty"`
}

// TraceResult — результат трассировки
type TraceResult struct {
	Direction TraceDirection `json:"direction"`
	StartLot  *TraceNode     `json:"start_lot"`
	Nodes     []*TraceNode   `json:"nodes"` // плоский список (для таблицы)
	Tree      []*TraceNode   `json:"tree"`  // дерево (для TreeView)
	TotalNodes int           `json:"total_nodes"`
	MaxDepth   int           `json:"max_depth"`
}

// TraceRepository — порт
type TraceRepository interface {
	TraceForward(ctx context.Context, db *sql.DB, lotID uuid.UUID) ([]*TraceNode, error)
	TraceBackward(ctx context.Context, db *sql.DB, lotID uuid.UUID) ([]*TraceNode, error)
	GetLotInfo(ctx context.Context, db *sql.DB, lotID uuid.UUID) (*TraceNode, error)
}
