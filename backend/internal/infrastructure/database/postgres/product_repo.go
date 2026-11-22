package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"canning-erp/internal/domain/product"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type ProductRepository struct {
	// *sql.DB берётся из контекста запроса (tenant isolation)
	// Методы принимают ctx, из которого handler достаёт *sql.DB
}

func NewProductRepository() *ProductRepository {
	return &ProductRepository{}
}

// Create — вставка нового продукта
func (r *ProductRepository) Create(ctx context.Context, db *sql.DB, p *product.Product) error {
	query := `
		INSERT INTO products (
			id, sku, barcode, name, description, category_id,
			product_type, status, base_uom_id, inventory_uom_id, procurement_uom_id,
			shelf_life_days, storage_temp_class, default_location_id,
			net_weight_kg, gross_weight_kg, volume_l, attributes,
			created_by, updated_by
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14,
			$15, $16, $17, $18,
			$19, $20
		)
	`

	attrsJSON, err := json.Marshal(p.Attributes)
	if err != nil {
		return fmt.Errorf("marshal attributes: %w", err)
	}

	_, err = db.ExecContext(ctx, query,
		p.ID, p.SKU, nullableString(p.Barcode), p.Name, nullableString(p.Description),
		nullableUUID(p.CategoryID), p.Type, p.Status, p.BaseUOMID, p.InventoryUOMID,
		nullableUUID(p.ProcurementUOMID), nullableInt(p.ShelfLifeDays), p.StorageTempClass,
		nullableUUID(p.DefaultLocationID), nullableFloat(p.NetWeightKg),
		nullableFloat(p.GrossWeightKg), nullableFloat(p.VolumeL), attrsJSON,
		p.CreatedBy, p.UpdatedBy,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return product.ErrDuplicateSKU
		}
		return fmt.Errorf("insert product: %w", err)
	}
	return nil
}

// GetByBarcode — поиск по штрихкоду (для мобильного склада)
func (r *ProductRepository) GetByBarcode(ctx context.Context, db *sql.DB, barcode string) (*product.Product, error) {
	query := `
		SELECT id, sku, barcode, name, description, category_id,
		       product_type, status, base_uom_id, inventory_uom_id, procurement_uom_id,
		       shelf_life_days, storage_temp_class, default_location_id,
		       net_weight_kg, gross_weight_kg, volume_l, attributes,
		       created_at, updated_at, created_by, updated_by
		FROM products
		WHERE barcode = $1 AND status != 'discontinued'
	`

	var p product.Product
	var barcodeNull, descNull sql.NullString
	var catID, procUOM, defLoc sql.NullString
	var shelfLife sql.NullInt64
	var netW, grossW, vol sql.NullFloat64
	var attrs []byte

	err := db.QueryRowContext(ctx, query, barcode).Scan(
		&p.ID, &p.SKU, &barcodeNull, &p.Name, &descNull, &catID,
		&p.Type, &p.Status, &p.BaseUOMID, &p.InventoryUOMID, &procUOM,
		&shelfLife, &p.StorageTempClass, &defLoc,
		&netW, &grossW, &vol, &attrs,
		&p.CreatedAt, &p.UpdatedAt, &p.CreatedBy, &p.UpdatedBy,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, product.ErrNotFound
		}
		return nil, fmt.Errorf("get product by barcode: %w", err)
	}

	// Маппинг nullable-полей
	p.Barcode = barcodeNull.String
	p.Description = descNull.String
	p.Attributes = unmarshalAttrs(attrs)
	// ... маппинг остальных nullable полей

	return &p, nil
}

// List — список с фильтрацией и пагинацией
func (r *ProductRepository) List(ctx context.Context, db *sql.DB, f product.Filter) ([]*product.Product, int, error) {
	var conditions []string
	var args []any
	argIdx := 1

	if f.Type != nil {
		conditions = append(conditions, fmt.Sprintf("product_type = $%d", argIdx))
		args = append(args, *f.Type)
		argIdx++
	}
	if f.Status != nil {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, *f.Status)
		argIdx++
	}
	if f.CategoryID != nil {
		conditions = append(conditions, fmt.Sprintf("category_id = $%d", argIdx))
		args = append(args, *f.CategoryID)
		argIdx++
	}
	if f.Search != "" {
		conditions = append(conditions, fmt.Sprintf("(name ILIKE $%d OR sku ILIKE $%d OR barcode ILIKE $%d)", argIdx, argIdx, argIdx))
		args = append(args, "%"+f.Search+"%")
		argIdx++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count
	countQuery := fmt.Sprintf("SELECT count(*) FROM products %s", whereClause)
	var total int
	if err := db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	// List
	limit := f.Limit
	if limit == 0 || limit > 100 {
		limit = 50
	}
	listQuery := fmt.Sprintf(`
		SELECT id, sku, barcode, name, product_type, status, base_uom_id, inventory_uom_id,
		       shelf_life_days, storage_temp_class, created_at, updated_at
		FROM products %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)
	args = append(args, limit, f.Offset)

	rows, err := db.QueryContext(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	var products []*product.Product
	for rows.Next() {
		var p product.Product
		var barcodeNull sql.NullString
		var shelfLife sql.NullInt64
		if err := rows.Scan(&p.ID, &p.SKU, &barcodeNull, &p.Name, &p.Type, &p.Status,
			&p.BaseUOMID, &p.InventoryUOMID, &shelfLife, &p.StorageTempClass,
			&p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan product: %w", err)
		}
		p.Barcode = barcodeNull.String
		products = append(products, &p)
	}

	return products, total, nil
}

// --- Helpers ---

func nullableInt(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableFloat(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func unmarshalAttrs(b []byte) map[string]any {
	if len(b) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

