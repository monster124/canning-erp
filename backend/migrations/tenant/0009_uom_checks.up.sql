-- ============================================================
-- БД Тенанта: целостность единиц измерения.
--
-- Конвертация: qty(base) = qty * factor_to_base.
-- factor = 0 → деление на ноль при обратной конвертации.
-- factor < 0 → бессмысленен (отрицательные количества).
--
-- Уставка данных: исправляем существующие некорректные строки
-- ДО добавления констрейнта, иначе миграция упадёт на dirty-данных.
-- ============================================================

-- Санитизация: NULL-фактор → 1.0 (нейтральный)
UPDATE uom_units
SET factor_to_base = 1.0, updated_at = now(), updated_by = 'migration_0009'
WHERE factor_to_base IS NULL;

-- Санитизация: нулевой/отрицательный фактор → 1.0
UPDATE uom_units
SET factor_to_base = 1.0, updated_at = now(), updated_by = 'migration_0009'
WHERE factor_to_base <= 0;

-- Фактор строго положителен
ALTER TABLE uom_units
    ADD CONSTRAINT chk_uom_factor_positive CHECK (factor_to_base > 0);

-- Нецелевые/сверхточные факторы: NUMERIC(18,9) уже ограничивает.
-- Дополнительно запретим бессмысленно огромные факторы (10^9 достаточно
-- для любых физически осмысленных единиц):
ALTER TABLE uom_units
    ADD CONSTRAINT chk_uom_factor_range CHECK (factor_to_base <= 1000000000);

-- Строгая типизация is_base (уже есть chk_uom_base_factor из 0001 —
-- гарантирует factor = 1.0 для базовой единицы, оставляем как есть).

-- Уникальность кода глобально (в 0001 — только в пределах категории;
-- дубликаты кодов в разных категориях допустимы по дизайну: "m" в length
-- и гипотетический "m" в count — оставляем, документируем).
CREATE INDEX IF NOT EXISTS idx_uom_units_code ON uom_units(code);

COMMENT ON CONSTRAINT chk_uom_factor_positive ON uom_units IS
'factor_to_base must be > 0: conversion qty_base = qty * factor; zero factor causes division by zero in reverse conversion';