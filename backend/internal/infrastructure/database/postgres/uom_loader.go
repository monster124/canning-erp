package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"canning-erp/internal/domain/uom"
	"github.com/google/uuid"
)

type UoMLoader struct{}

func NewUoMLoader() *UoMLoader { return &UoMLoader{} }

// LoadAll — читает все uom_units в слайс для Converter.Load.
// Таблица мала (десятки строк) — полная загрузка дешевле инкрементального кэша.
func (l *UoMLoader) LoadAll(ctx context.Context, db *sql.DB) ([]uom.Unit, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, category_id, code, factor_to_base
		FROM uom_units
		WHERE is_active = true
	`)
	if err != nil {
		return nil, fmt.Errorf("load uom units: %w", err)
	}
	defer rows.Close()

	units := make([]uom.Unit, 0, 32)
	for rows.Next() {
		var u uom.Unit
		if err := rows.Scan(&u.ID, &u.CategoryID, &u.Code, &u.Factor); err != nil {
			return nil, fmt.Errorf("scan uom unit: %w", err)
		}
		units = append(units, u)
	}
	return units, rows.Err()
}

// Warmup — загрузка кэша конвертера для конкретной БД (тенанта).
// Вызывается лениво: при первом Convert miss (см. uom.WithConverter helper)
// или при создании подключения в TenantConnectionPool.
func WarmupConverter(ctx context.Context, db *sql.DB, conv *uom.Converter) error {
	units, err := NewUoMLoader().LoadAll(ctx, db)
	if err != nil {
		return err
	}
	conv.Load(units)
	return nil
}

var _ = uuid.Nil // import guard