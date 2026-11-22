ALTER TABLE uom_units DROP CONSTRAINT IF EXISTS chk_uom_factor_range;
ALTER TABLE uom_units DROP CONSTRAINT IF EXISTS chk_uom_factor_positive;
DROP INDEX IF EXISTS idx_uom_units_code;