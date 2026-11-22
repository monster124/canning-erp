package mrp

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"
)

// BOMExploder — порт для разворачивания многоуровневых BOM
type BOMExploder interface {
	// Explode — разворачивает BOM продукта на все уровни
	// Возвращает плоский список компонентов с количеством на единицу ГП
	Explode(ctx context.Context, db *sql.DB, productID uuid.UUID, qty float64) ([]BOMComponent, error)
}

// BOMComponent — компонент после explosion
type BOMComponent struct {
	ProductID    uuid.UUID
	UOMID        uuid.UUID
	Quantity     float64       // На единицу ГП (с учётом scrap factor)
	BOMLevel     int           // Уровень в иерархии (1 = прямое сырьё)
	ParentProductID uuid.UUID  // Родительский продукт
	OperationType string       // Привязка к операции (опционально)
	ScrapFactor   float64      // Коэффициент потерь
}

// ================================================================
// bomExploderImpl — реализация с рекурсивным обходом PostgreSQL
// ================================================================

type bomExploderImpl struct{}

func NewBOMExploder() BOMExploder {
	return &bomExploderImpl{}
}

// Explode — рекурсивное разворачивание BOM через SQL CTE
//
// Использует WITH RECURSIVE для обхода многоуровневых BOM.
// Предполагает, что таблицы bom_versions и bom_lines существуют (Промт 4).
//
// Структура BOM (из Промта 4):
//   bom_headers (product_id)
//   bom_versions (header_id, version_no, valid_from, valid_to, status)
//   bom_lines (version_id, component_product_id, quantity, uom_id, scrap_factor, operation_type)
func (e *bomExploderImpl) Explode(
	ctx context.Context,
	db *sql.DB,
	productID uuid.UUID,
	qty float64,
) ([]BOMComponent, error) {

	// Рекурсивный CTE: обходим BOM снизу-вверх, начиная с готового продукта
	//
	// Уровень 0: сам готовый продукт (qty = запрошенное количество)
	// Уровень 1+: компоненты из BOM lines, умноженные на количество родителя
	query := `
		WITH RECURSIVE bom_tree AS (
			-- Базовый уровень: готовый продукт
			SELECT
				$1::uuid AS root_product_id,
				$1::uuid AS component_product_id,
				$2::numeric AS quantity_per_unit,
				1::numeric AS total_quantity,
				0 AS bom_level,
				NULL::uuid AS parent_product_id,
				NULL::varchar AS operation_type,
				1.0::numeric AS scrap_factor,
				NULL::uuid AS uom_id

			UNION ALL

			-- Рекурсивный шаг: для каждого компонента находим его BOM-компоненты
			SELECT
				bt.root_product_id,
				bl.component_product_id,
				bl.quantity AS quantity_per_unit,
				bt.total_quantity * bl.quantity * COALESCE(bl.scrap_factor, 1.0) AS total_quantity,
				bt.bom_level + 1 AS bom_level,
				bt.component_product_id AS parent_product_id,
				bl.operation_type,
				COALESCE(bl.scrap_factor, 1.0) AS scrap_factor,
				bl.uom_id
			FROM bom_tree bt
			JOIN bom_headers bh ON bh.product_id = bt.component_product_id
			JOIN bom_versions bv ON bv.header_id = bh.id
				AND bv.status = 'approved'
				AND bv.valid_from <= now()
				AND (bv.valid_to IS NULL OR bv.valid_to > now())
			JOIN bom_lines bl ON bl.version_id = bv.id
			WHERE bt.bom_level < 10  -- Защита от бесконечной рекурсии
		)
		SELECT
			component_product_id,
			uom_id,
			total_quantity,
			bom_level,
			parent_product_id,
			operation_type,
			scrap_factor
		FROM bom_tree
		WHERE bom_level > 0  -- Исключаем сам ГП
		ORDER BY bom_level, component_product_id
	`

	rows, err := db.QueryContext(ctx, query, productID, qty)
	if err != nil {
		return nil, fmt.Errorf("bom explosion query: %w", err)
	}
	defer rows.Close()

	var components []BOMComponent
	for rows.Next() {
		var c BOMComponent
		var opType, uomID sql.NullString
		var scrapFactor float64

		if err := rows.Scan(
			&c.ProductID, &uomID, &c.Quantity, &c.BOMLevel,
			&c.ParentProductID, &opType, &scrapFactor,
		); err != nil {
			return nil, fmt.Errorf("scan bom component: %w", err)
		}

		if uomID.Valid {
			c.UOMID, _ = uuid.Parse(uomID.String)
		}
		c.OperationType = opType.String
		c.ScrapFactor = scrapFactor

		components = append(components, c)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("bom explosion iteration: %w", err)
	}

	return components, nil
}
