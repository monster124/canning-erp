-- Откат в обратном порядке

ALTER TABLE production_orders DROP CONSTRAINT IF EXISTS fk_po_bom_version;

DROP TRIGGER IF EXISTS trg_bom_lines_updated    ON bom_lines;
DROP TRIGGER IF EXISTS trg_bom_versions_updated ON bom_versions;
DROP TRIGGER IF EXISTS trg_bom_headers_updated  ON bom_headers;

DROP TRIGGER IF EXISTS trg_bom_version_validate_approved ON bom_versions;
DROP FUNCTION IF EXISTS fn_bom_version_validate_approved();

DROP TABLE IF EXISTS bom_lines;
DROP TABLE IF EXISTS bom_versions;
DROP TABLE IF EXISTS bom_headers;

DROP TYPE IF EXISTS bom_version_status;