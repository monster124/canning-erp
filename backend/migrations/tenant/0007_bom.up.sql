-- ============================================================
-- БД Тенанта: BOM — версионные рецептуры (SCD Type 2)
-- Совместимо с MRP-CTE (Prompt 8) и production (Prompt 7)
-- ============================================================

CREATE TYPE bom_version_status AS ENUM (
    'draft',       -- Черновик (редактируется)
    'approved',    -- Утверждён (действующая рецептура)
    'archived'     -- Архив (заменена новой версией)
);

-- ============================================================
-- Таблица: bom_headers
-- Один заголовок BOM на продукт (UNIQUE)
-- ============================================================
CREATE TABLE bom_headers (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id  UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,

    -- Аудит
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by  VARCHAR(255) NOT NULL,
    updated_by  VARCHAR(255) NOT NULL,

    CONSTRAINT uk_bom_header_product UNIQUE (product_id)
);

CREATE INDEX idx_bom_headers_product ON bom_headers(product_id);

-- ============================================================
-- Таблица: bom_versions
-- SCD Type 2: valid_from / valid_to
-- Одна действующая (approved) версия на header
-- ============================================================
CREATE TABLE bom_versions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    header_id    UUID NOT NULL REFERENCES bom_headers(id) ON DELETE CASCADE,
    version_no   INTEGER NOT NULL,
    status       bom_version_status NOT NULL DEFAULT 'draft',

    -- Историчность (SCD Type 2)
    valid_from   TIMESTAMPTZ,          -- Устанавливается при approval
    valid_to     TIMESTAMPTZ,          -- Устанавливается при archive/замене
    approved_at  TIMESTAMPTZ,
    approved_by  VARCHAR(255),

    notes        TEXT,

    -- Аудит
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by   VARCHAR(255) NOT NULL,
    updated_by   VARCHAR(255) NOT NULL,

    CONSTRAINT uk_bom_version UNIQUE (header_id, version_no),
    CONSTRAINT chk_bom_version_period CHECK (
        valid_from IS NULL OR valid_to IS NULL OR valid_to > valid_from
    )
);

-- ЖЁСТКАЯ гарантия: не более одной approved-версии на header
-- (partial unique index — единственный корректный способ в PostgreSQL
--  ограничить "один approved на группу строк")
CREATE UNIQUE INDEX uk_bom_versions_one_approved
    ON bom_versions(header_id) WHERE status = 'approved';

-- Индексы под MRP-CTE (join: header → approved version в валидном периоде)
CREATE INDEX idx_bom_versions_header_status
    ON bom_versions(header_id, status, valid_from, valid_to);
CREATE INDEX idx_bom_versions_approved
    ON bom_versions(header_id) WHERE status = 'approved';

-- ============================================================
-- Таблица: bom_lines
-- Компоненты рецептуры. Один компонент может использоваться
-- на разных этапах (operation_type), но один раз на этап.
-- ============================================================
CREATE TABLE bom_lines (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    version_id           UUID NOT NULL REFERENCES bom_versions(id) ON DELETE CASCADE,
    component_product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,

    -- Количество на ЕДИНИЦУ готового продукта
    quantity             NUMERIC(18,6) NOT NULL,
    uom_id               UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Коэффициент потерь (1.05 = +5% на технологические потери)
    scrap_factor         NUMERIC(8,4) NOT NULL DEFAULT 1.0,

    -- Привязка к этапу производства (NULL = не привязан).
    -- Используется существующий enum из миграции 0004.
    operation_type       operation_type,

    notes                TEXT,

    -- Аудит
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by           VARCHAR(255) NOT NULL,
    updated_by           VARCHAR(255) NOT NULL,

    CONSTRAINT chk_bom_line_qty   CHECK (quantity > 0),
    CONSTRAINT chk_bom_line_scrap CHECK (scrap_factor >= 1.0 AND scrap_factor <= 10.0)
);

CREATE INDEX idx_bom_lines_version   ON bom_lines(version_id);
CREATE INDEX idx_bom_lines_component ON bom_lines(component_product_id);

-- Запрет дублей: (component, operation) уникален в пределах версии.
-- NULLS NOT DISTINCT (PostgreSQL 15+): NULL operation_type считается
-- равным другому NULL — иначе (v, p, NULL) можно вставить дважды.
CREATE UNIQUE INDEX uk_bom_line_component_op
    ON bom_lines(version_id, component_product_id, operation_type) NULLS NOT DISTINCT;

-- ============================================================
-- Триггер: валидация при переходе в approved
-- Даёт человекочитаемую ошибку ДО срабатывания unique index
-- ============================================================
CREATE OR REPLACE FUNCTION fn_bom_version_validate_approved()
RETURNS TRIGGER AS $$
DECLARE
    conflicts INTEGER;
BEGIN
    IF NEW.status = 'approved' THEN
        -- valid_from обязателен для действующей версии
        IF NEW.valid_from IS NULL THEN
            RAISE EXCEPTION 'approved BOM version must have valid_from set'
                USING ERRCODE = 'check_violation';
        END IF;

        -- Поиск другой approved-версии с пересекающимся периодом
        SELECT count(*) INTO conflicts
        FROM bom_versions v
        WHERE v.header_id = NEW.header_id
          AND v.id <> NEW.id
          AND v.status = 'approved'
          AND (v.valid_from IS NULL OR NEW.valid_to IS NULL OR v.valid_from < NEW.valid_to)
          AND (NEW.valid_from IS NULL OR v.valid_to IS NULL OR NEW.valid_from < v.valid_to);

        IF conflicts > 0 THEN
            RAISE EXCEPTION 'another approved BOM version with overlapping validity period exists'
                USING ERRCODE = 'unique_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_bom_version_validate_approved
    BEFORE INSERT OR UPDATE OF status, valid_from, valid_to ON bom_versions
    FOR EACH ROW EXECUTE FUNCTION fn_bom_version_validate_approved();

-- ============================================================
-- Триггеры: автообновление updated_at
-- ============================================================
CREATE TRIGGER trg_bom_headers_updated  BEFORE UPDATE ON bom_headers  FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_bom_versions_updated BEFORE UPDATE ON bom_versions FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_bom_lines_updated    BEFORE UPDATE ON bom_lines    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

-- ============================================================
-- FK: production_orders.bom_version_id → bom_versions.id
--
-- Поле bom_version_id никогда не заполнялось осмысленно
-- (BOM-таблиц не существовало — production-модуль не мог работать),
-- поэтому любое не-NULL значение заведомо мусорное.
-- Очистка перед добавлением FK — безопасна.
-- ============================================================
UPDATE production_orders SET bom_version_id = NULL WHERE bom_version_id IS NOT NULL;

ALTER TABLE production_orders
    ADD CONSTRAINT fk_po_bom_version
    FOREIGN KEY (bom_version_id) REFERENCES bom_versions(id) ON DELETE RESTRICT;