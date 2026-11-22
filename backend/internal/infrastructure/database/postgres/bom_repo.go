package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"canning-erp/internal/domain/bom"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type BOMRepository struct{}

func NewBOMRepository() *BOMRepository { return &BOMRepository{} }

// ================================================================
// Headers
// ================================================================

func (r *BOMRepository) CreateHeader(ctx context.Context, db bom.DBTX, h *bom.Header) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO bom_headers (id, product_id, created_by, updated_by)
		VALUES ($1, $2, $3, $3)
	`, h.ID, h.ProductID, h.CreatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			return bom.ErrHeaderAlreadyExists
		}
		return fmt.Errorf("insert bom header: %w", err)
	}
	return nil
}

func (r *BOMRepository) GetHeaderByID(ctx context.Context, db bom.DBTX, id uuid.UUID) (*bom.Header, error) {
	var h bom.Header
	err := db.QueryRowContext(ctx, `
		SELECT id, product_id, created_at, updated_at, created_by, updated_by
		FROM bom_headers WHERE id = $1
	`, id).Scan(&h.ID, &h.ProductID, &h.CreatedAt, &h.UpdatedAt, &h.CreatedBy, &h.UpdatedBy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, bom.ErrHeaderNotFound
		}
		return nil, fmt.Errorf("get bom header: %w", err)
	}
	return &h, nil
}

func (r *BOMRepository) GetHeaderByProductID(ctx context.Context, db bom.DBTX, productID uuid.UUID) (*bom.Header, error) {
	var h bom.Header
	err := db.QueryRowContext(ctx, `
		SELECT id, product_id, created_at, updated_at, created_by, updated_by
		FROM bom_headers WHERE product_id = $1
	`, productID).Scan(&h.ID, &h.ProductID, &h.CreatedAt, &h.UpdatedAt, &h.CreatedBy, &h.UpdatedBy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, bom.ErrHeaderNotFound
		}
		return nil, fmt.Errorf("get bom header by product: %w", err)
	}
	return &h, nil
}

// ================================================================
// Versions
// ================================================================

const bomVersionCols = `
	bv.id, bv.header_id, bv.version_no, bv.status, bv.valid_from, bv.valid_to,
	bv.approved_at, bv.approved_by, bv.notes,
	bv.created_at, bv.updated_at, bv.created_by, bv.updated_by
`

func scanBOMVersion(row rowScanner) (*bom.Version, error) {
	var v bom.Version
	var validFrom, validTo, approvedAt sql.NullTime
	var approvedBy, notes sql.NullString

	err := row.Scan(
		&v.ID, &v.HeaderID, &v.VersionNo, &v.Status, &validFrom, &validTo,
		&approvedAt, &approvedBy, &notes,
		&v.CreatedAt, &v.UpdatedAt, &v.CreatedBy, &v.UpdatedBy,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, bom.ErrVersionNotFound
		}
		return nil, err
	}
	if validFrom.Valid {
		v.ValidFrom = &validFrom.Time
	}
	if validTo.Valid {
		v.ValidTo = &validTo.Time
	}
	if approvedAt.Valid {
		v.ApprovedAt = &approvedAt.Time
	}
	v.ApprovedBy = approvedBy.String
	v.Notes = notes.String
	return &v, nil
}

func (r *BOMRepository) CreateVersion(ctx context.Context, db bom.DBTX, v *bom.Version) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO bom_versions (id, header_id, version_no, status, notes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $6)
	`, v.ID, v.HeaderID, v.VersionNo, v.Status, nullableString(v.Notes), v.CreatedBy)
	if err != nil {
		if isUniqueViolation(err) {
			// Конкурентное создание версии с тем же номером
			return fmt.Errorf("version_no %d already exists for header: %w", v.VersionNo, err)
		}
		return fmt.Errorf("insert bom version: %w", err)
	}
	return nil
}

func (r *BOMRepository) GetVersionByID(ctx context.Context, db bom.DBTX, id uuid.UUID) (*bom.Version, error) {
	return scanBOMVersion(db.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT %s FROM bom_versions bv WHERE bv.id = $1`, bomVersionCols), id))
}

// GetVersionByIDForUpdate — блокировка версии до конца транзакции
func (r *BOMRepository) GetVersionByIDForUpdate(ctx context.Context, tx bom.DBTX, id uuid.UUID) (*bom.Version, error) {
	return scanBOMVersion(tx.QueryRowContext(ctx,
		fmt.Sprintf(`SELECT %s FROM bom_versions bv WHERE bv.id = $1 FOR UPDATE`, bomVersionCols), id))
}

func (r *BOMRepository) ListVersionsByHeader(ctx context.Context, db bom.DBTX, headerID uuid.UUID) ([]*bom.Version, error) {
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s FROM bom_versions bv WHERE bv.header_id = $1 ORDER BY bv.version_no DESC
	`, bomVersionCols), headerID)
	if err != nil {
		return nil, fmt.Errorf("list bom versions: %w", err)
	}
	defer rows.Close()

	var versions []*bom.Version
	for rows.Next() {
		v, err := scanBOMVersion(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// GetApprovedVersionByProduct — действующая версия продукта.
// Используется production (PlanOrder) и является семантикой MRP-CTE.
func (r *BOMRepository) GetApprovedVersionByProduct(ctx context.Context, db bom.DBTX, productID uuid.UUID) (*bom.Version, error) {
	return scanBOMVersion(db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT %s
		FROM bom_versions bv
		JOIN bom_headers bh ON bh.id = bv.header_id
		WHERE bh.product_id = $1
		  AND bv.status = 'approved'
		  AND bv.valid_from <= now()
		  AND (bv.valid_to IS NULL OR bv.valid_to > now())
		ORDER BY bv.valid_from DESC
		LIMIT 1
	`, bomVersionCols), productID))
}

func (r *BOMRepository) ApproveVersionTx(ctx context.Context, tx bom.DBTX, versionID uuid.UUID, approvedBy string) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE bom_versions
		SET status = 'approved',
		    valid_from = now(),
		    valid_to = NULL,
		    approved_at = now(),
		    approved_by = $2,
		    updated_at = now(),
		    updated_by = $2
		WHERE id = $1 AND status = 'draft'
	`, versionID, approvedBy)
	if err != nil {
		return fmt.Errorf("approve bom version: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return bom.ErrVersionNotDraft
	}
	return nil
}

func (r *BOMRepository) ArchiveVersionTx(ctx context.Context, tx bom.DBTX, versionID uuid.UUID, archivedBy string) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE bom_versions
		SET status = 'archived',
		    valid_to = COALESCE(valid_to, now()),
		    updated_at = now(),
		    updated_by = $2
		WHERE id = $1 AND status = 'approved'
	`, versionID, archivedBy)
	if err != nil {
		return fmt.Errorf("archive bom version: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return bom.ErrVersionNotApproved
	}
	return nil
}

// ArchiveCurrentApprovedTx — SCD Type 2: закрывает период текущей
// approved-версии. Вызывается ДО ApproveVersionTx в одной транзакции,
// чтобы триггер и partial unique index не конфликтовали.
func (r *BOMRepository) ArchiveCurrentApprovedTx(ctx context.Context, tx bom.DBTX, headerID uuid.UUID, archivedBy string) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		UPDATE bom_versions
		SET status = 'archived',
		    valid_to = now(),
		    updated_at = now(),
		    updated_by = $2
		WHERE header_id = $1 AND status = 'approved'
	`, headerID, archivedBy)
	if err != nil {
		return 0, fmt.Errorf("archive current approved: %w", err)
	}
	return res.RowsAffected()
}

func (r *BOMRepository) NextVersionNo(ctx context.Context, db bom.DBTX, headerID uuid.UUID) (int, error) {
	var next int
	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(version_no), 0) + 1 FROM bom_versions WHERE header_id = $1
	`, headerID).Scan(&next)
	return next, err
}

// ================================================================
// Lines
// ================================================================

const bomLineCols = `
	bl.id, bl.version_id, bl.component_product_id, bl.quantity, bl.uom_id,
	bl.scrap_factor, bl.operation_type::text, bl.notes,
	bl.created_at, bl.updated_at, bl.created_by, bl.updated_by
`

func scanBOMLine(row rowScanner) (*bom.Line, error) {
	var l bom.Line
	var opType, notes sql.NullString

	err := row.Scan(
		&l.ID, &l.VersionID, &l.ComponentProductID, &l.Quantity, &l.UOMID,
		&l.ScrapFactor, &opType, &notes,
		&l.CreatedAt, &l.UpdatedAt, &l.CreatedBy, &l.UpdatedBy,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, bom.ErrLineNotFound
		}
		return nil, err
	}
	if opType.Valid {
		l.OperationType = &opType.String
	}
	l.Notes = notes.String
	return &l, nil
}

func (r *BOMRepository) AddLine(ctx context.Context, db bom.DBTX, line *bom.Line) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO bom_lines
			(id, version_id, component_product_id, quantity, uom_id,
			 scrap_factor, operation_type, notes, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
	`,
		line.ID, line.VersionID, line.ComponentProductID, line.Quantity, line.UOMID,
		line.ScrapFactor, enumOrNull(line.OperationType), nullableString(line.Notes),
		line.CreatedBy,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return bom.ErrDuplicateComponent
		}
		return fmt.Errorf("insert bom line: %w", err)
	}
	return nil
}

func (r *BOMRepository) UpdateLine(ctx context.Context, db bom.DBTX, line *bom.Line) error {
	res, err := db.ExecContext(ctx, `
		UPDATE bom_lines
		SET component_product_id = $2, quantity = $3, uom_id = $4,
		    scrap_factor = $5, operation_type = $6, notes = $7,
		    updated_at = now(), updated_by = $8
		WHERE id = $1
	`,
		line.ID, line.ComponentProductID, line.Quantity, line.UOMID,
		line.ScrapFactor, enumOrNull(line.OperationType), nullableString(line.Notes),
		line.UpdatedBy,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return bom.ErrDuplicateComponent
		}
		return fmt.Errorf("update bom line: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return bom.ErrLineNotFound
	}
	return nil
}

func (r *BOMRepository) RemoveLine(ctx context.Context, db bom.DBTX, lineID uuid.UUID) error {
	res, err := db.ExecContext(ctx, `DELETE FROM bom_lines WHERE id = $1`, lineID)
	if err != nil {
		return fmt.Errorf("delete bom line: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return bom.ErrLineNotFound
	}
	return nil
}

func (r *BOMRepository) GetLineByID(ctx context.Context, db bom.DBTX, lineID uuid.UUID) (*bom.Line, error) {
	return scanBOMLine(db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT %s FROM bom_lines bl WHERE bl.id = $1
	`, bomLineCols), lineID))
}

func (r *BOMRepository) GetLinesByVersion(ctx context.Context, db bom.DBTX, versionID uuid.UUID) ([]*bom.Line, error) {
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s FROM bom_lines bl WHERE bl.version_id = $1 ORDER BY bl.created_at
	`, bomLineCols), versionID)
	if err != nil {
		return nil, fmt.Errorf("get bom lines: %w", err)
	}
	defer rows.Close()

	var lines []*bom.Line
	for rows.Next() {
		l, err := scanBOMLine(rows)
		if err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

func (r *BOMRepository) GetLinesWithProductInfo(ctx context.Context, db bom.DBTX, versionID uuid.UUID) ([]bom.LineWithProduct, error) {
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s,
		       p.sku, p.name, p.product_type::text, u.symbol
		FROM bom_lines bl
		JOIN products p  ON p.id = bl.component_product_id
		JOIN uom_units u ON u.id = bl.uom_id
		WHERE bl.version_id = $1
		ORDER BY p.name
	`, bomLineCols), versionID)
	if err != nil {
		return nil, fmt.Errorf("get bom lines with product info: %w", err)
	}
	defer rows.Close()

	var lines []bom.LineWithProduct
	for rows.Next() {
		var lw bom.LineWithProduct
		var opType, notes sql.NullString

		err := rows.Scan(
			&lw.ID, &lw.VersionID, &lw.ComponentProductID, &lw.Quantity, &lw.UOMID,
			&lw.ScrapFactor, &opType, &notes,
			&lw.CreatedAt, &lw.UpdatedAt, &lw.CreatedBy, &lw.UpdatedBy,
			&lw.ProductSKU, &lw.ProductName, &lw.ProductType, &lw.UOMSymbol,
		)
		if err != nil {
			return nil, fmt.Errorf("scan bom line with product: %w", err)
		}
		if opType.Valid {
			lw.OperationType = &opType.String
		}
		lw.Notes = notes.String
		lines = append(lines, lw)
	}
	return lines, rows.Err()
}

// CopyLines — клонирование строк при создании новой версии из существующей
func (r *BOMRepository) CopyLines(ctx context.Context, tx bom.DBTX, fromVersionID, toVersionID uuid.UUID, createdBy string) (int, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO bom_lines
			(version_id, component_product_id, quantity, uom_id,
			 scrap_factor, operation_type, notes, created_by, updated_by)
		SELECT $2, component_product_id, quantity, uom_id,
		       scrap_factor, operation_type, notes, $3, $3
		FROM bom_lines
		WHERE version_id = $1
	`, fromVersionID, toVersionID, createdBy)
	if err != nil {
		return 0, fmt.Errorf("copy bom lines: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ================================================================
// Валидация
// ================================================================

func (r *BOMRepository) GetProductInfo(ctx context.Context, db bom.DBTX, productID uuid.UUID) (*bom.ProductInfo, error) {
	var info bom.ProductInfo
	err := db.QueryRowContext(ctx, `
		SELECT id, product_type::text, status::text FROM products WHERE id = $1
	`, productID).Scan(&info.ID, &info.Type, &info.Status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, bom.ErrProductNotFound
		}
		return nil, fmt.Errorf("get product info: %w", err)
	}
	return &info, nil
}

func (r *BOMRepository) UOMExists(ctx context.Context, db bom.DBTX, uomID uuid.UUID) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM uom_units WHERE id = $1)`, uomID,
	).Scan(&exists)
	return exists, err
}

// WouldCreateCycle — создал бы цикл добавление componentID в BOM продукта productID?
//
// Цикл существует, если productID достижим из componentID
// через цепочку approved-BOM (UNION дедуплицирует → гарантированная
// терминация даже при повреждённых данных).
//
// ⚠️ Проверяются только approved-версии: draft-рецептуры не участвуют
// в MRP-экспансии и могут быть исправлены до approval. Финальная
// проверка повторяется в ApproveVersion.
func (r *BOMRepository) WouldCreateCycle(ctx context.Context, db bom.DBTX, productID, componentID uuid.UUID) (bool, error) {
	if productID == componentID {
		return true, nil // Тривиальный цикл — сам на себя
	}

	var found bool
	err := db.QueryRowContext(ctx, `
		WITH RECURSIVE component_tree AS (
			-- Стартуем от добавляемого компонента
			SELECT $2::uuid AS product_id
			UNION
			-- Расширяем через approved-BOM компонентов
			SELECT bl.component_product_id
			FROM component_tree ct
			JOIN bom_headers bh ON bh.product_id = ct.product_id
			JOIN bom_versions bv ON bv.header_id = bh.id AND bv.status = 'approved'
			JOIN bom_lines bl ON bl.version_id = bv.id
		)
		SELECT EXISTS (SELECT 1 FROM component_tree WHERE product_id = $1)
	`, productID, componentID).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("cycle check: %w", err)
	}
	return found, nil
}

// WouldVersionCreateCycle — создал бы цикл approval версии?
// Стартуем от прямых компонентов версии, расширяем через approved-BOM,
// ищем продукт header'а.
func (r *BOMRepository) WouldVersionCreateCycle(ctx context.Context, db bom.DBTX, versionID, headerProductID uuid.UUID) (bool, error) {
	var found bool
	err := db.QueryRowContext(ctx, `
		WITH RECURSIVE tree AS (
			-- Уровень 1: прямые компоненты утверждаемой версии
			SELECT bl.component_product_id AS product_id
			FROM bom_lines bl
			WHERE bl.version_id = $1
			UNION
			-- Расширяем через approved-BOM
			SELECT bl2.component_product_id
			FROM tree t
			JOIN bom_headers bh ON bh.product_id = t.product_id
			JOIN bom_versions bv ON bv.header_id = bh.id AND bv.status = 'approved'
			JOIN bom_lines bl2 ON bl2.version_id = bv.id
		)
		SELECT EXISTS (SELECT 1 FROM tree WHERE product_id = $2)
	`, versionID, headerProductID).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("version cycle check: %w", err)
	}
	return found, nil
}

// ================================================================
// Helpers
// ================================================================

func enumOrNull(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

