-- ============================================================
-- БД Тенанта: Складской модуль — запасы, партии, движения
-- ============================================================

-- ============================================================
-- ENUM-типы
-- ============================================================

-- Тип складского движения
CREATE TYPE movement_type AS ENUM (
    'receipt',          -- Приход от поставщика
    'production_in',    -- Приход готовой продукции с производства
    'issue',            -- Списание в производство / на продажу
    'transfer_in',      -- Перемещение: приход в локацию
    'transfer_out',     -- Перемещение: расход из локации
    'adjustment_in',    -- Корректировка + (инвентаризация)
    'adjustment_out',   -- Корректировка − (инвентаризация)
    'scrap',            -- Списание брака / истёкшего срока
    'return_in'         -- Возврат от клиента
);

-- Статус партии
CREATE TYPE lot_status AS ENUM (
    'active',           -- Годна к использованию
    'quarantine',       -- На карантине (проверка качества)
    'blocked',          -- Заблокирована (брак, истёк срок)
    'expired',          -- Истёк срок годности
    'depleted'          -- Полностью израсходована
);

-- Статус документа движения
CREATE TYPE doc_status AS ENUM (
    'draft',            -- Черновик
    'confirmed',        -- Подтверждён (движения созданы)
    'cancelled'         -- Отменён
);

-- ============================================================
-- Таблица: stock_lots
-- Партия товара — неделимая единица учёта для FEFO
-- ============================================================
CREATE TABLE stock_lots (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    lot_number          VARCHAR(100) NOT NULL,              -- Номер партии (от поставщика или внутренний)
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    location_id         UUID NOT NULL REFERENCES storage_locations(id) ON DELETE RESTRICT,

    -- Количество (в единицах складского учёта продукта)
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,
    qty_received        NUMERIC(18,3) NOT NULL,             -- Сколько пришло изначально
    qty_available       NUMERIC(18,3) NOT NULL,             -- Текущий остаток (уменьшается при списании)
    qty_reserved        NUMERIC(18,3) NOT NULL DEFAULT 0,   -- Зарезервировано под заказы

    -- FEFO-критичные поля
    production_date     DATE,                               -- Дата производства
    expiry_date         DATE,                               -- Срок годности (NULL = не регламентирован)
    received_at         TIMESTAMPTZ NOT NULL DEFAULT now(), -- Дата прихода на склад

    -- Источник
    supplier_id         UUID REFERENCES suppliers(id) ON DELETE SET NULL,
    supplier_lot        VARCHAR(100),                       -- Партия поставщика
    production_order_id UUID,                               -- Если произведено internally (FK добавится в Промте 7)

    -- Качество
    status              lot_status NOT NULL DEFAULT 'active',
    quality_certificate VARCHAR(100),                       -- Номер сертификата качества
    temperature_log     JSONB,                              -- Температурная история {"readings": [...]}

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    -- Одна партия в одной локации
    CONSTRAINT uk_lot_location UNIQUE (lot_number, warehouse_id, location_id),

    -- Контроль консистентности
    CONSTRAINT chk_lot_qty_nonneg CHECK (qty_received >= 0 AND qty_available >= 0 AND qty_reserved >= 0),
    CONSTRAINT chk_lot_reserved CHECK (qty_reserved <= qty_available),
    CONSTRAINT chk_lot_dates CHECK (
        production_date IS NULL OR expiry_date IS NULL OR expiry_date >= production_date
    )
);

-- Индексы для FEFO-выборки (критично!)
CREATE INDEX idx_stock_lots_fefo
    ON stock_lots(product_id, warehouse_id, expiry_date ASC NULLS LAST, received_at ASC)
    WHERE status = 'active' AND qty_available > 0;

CREATE INDEX idx_stock_lots_product_wh      ON stock_lots(product_id, warehouse_id);
CREATE INDEX idx_stock_lots_location        ON stock_lots(location_id);
CREATE INDEX idx_stock_lots_expiry          ON stock_lots(expiry_date) WHERE expiry_date IS NOT NULL;
CREATE INDEX idx_stock_lots_status          ON stock_lots(status);
CREATE INDEX idx_stock_lots_lot_number      ON stock_lots(lot_number);

-- ============================================================
-- Таблица: stock_movements
-- Журнал всех движений (неизменяемый — append-only)
-- ============================================================
CREATE TABLE stock_movements (
    id                  BIGSERIAL PRIMARY KEY,

    -- Тип и направление
    movement_type       movement_type NOT NULL,
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    lot_id              UUID REFERENCES stock_lots(id) ON DELETE RESTRICT,

    -- Локации
    from_warehouse_id   UUID REFERENCES warehouses(id) ON DELETE RESTRICT,
    from_location_id    UUID REFERENCES storage_locations(id) ON DELETE RESTRICT,
    to_warehouse_id     UUID REFERENCES warehouses(id) ON DELETE RESTRICT,
    to_location_id      UUID REFERENCES storage_locations(id) ON DELETE RESTRICT,

    -- Количество
    quantity            NUMERIC(18,3) NOT NULL,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Документ-основание
    doc_type            VARCHAR(50) NOT NULL,               -- receipt, issue_order, transfer_order, count_sheet
    doc_id              UUID,                               -- ID документа
    doc_number          VARCHAR(50),                        -- Читаемый номер документа

    -- Доп. информация
    reason              VARCHAR(255),                       -- Причина списания/корректировки
    unit_cost           NUMERIC(14,4),                      -- Себестоимость за единицу (для прихода)
    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_movements_lot         ON stock_movements(lot_id);
CREATE INDEX idx_movements_product     ON stock_movements(product_id);
CREATE INDEX idx_movements_type        ON stock_movements(movement_type);
CREATE INDEX idx_movements_doc         ON stock_movements(doc_type, doc_id);
CREATE INDEX idx_movements_created     ON stock_movements(created_at DESC);
CREATE INDEX idx_movements_from_wh     ON stock_movements(from_warehouse_id);
CREATE INDEX idx_movements_to_wh       ON stock_movements(to_warehouse_id);

-- ============================================================
-- Таблица: stock_balances
-- Агрегированные остатки по продукту + склад + локация
-- Поддерживается триггером из stock_movements (или пересчитывается в use-case)
-- ============================================================
CREATE TABLE stock_balances (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    location_id         UUID NOT NULL REFERENCES storage_locations(id) ON DELETE CASCADE,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    qty_on_hand         NUMERIC(18,3) NOT NULL DEFAULT 0,   -- Фактический остаток
    qty_reserved        NUMERIC(18,3) NOT NULL DEFAULT 0,   -- Зарезервировано
    qty_available       NUMERIC(18,3) GENERATED ALWAYS AS (qty_on_hand - qty_reserved) STORED,

    last_movement_at    TIMESTAMPTZ,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uk_balance_key UNIQUE (product_id, warehouse_id, location_id),
    CONSTRAINT chk_balance_nonneg CHECK (qty_on_hand >= 0 AND qty_reserved >= 0)
);

CREATE INDEX idx_balances_product_wh   ON stock_balances(product_id, warehouse_id);
CREATE INDEX idx_balances_location     ON stock_balances(location_id);
CREATE INDEX idx_balances_available    ON stock_balances(qty_available) WHERE qty_available > 0;

-- ============================================================
-- Таблица: receipt_documents
-- Документы приёмки
-- ============================================================
CREATE TABLE receipt_documents (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_number          VARCHAR(50) NOT NULL UNIQUE,
    doc_date            DATE NOT NULL DEFAULT CURRENT_DATE,
    supplier_id         UUID REFERENCES suppliers(id) ON DELETE SET NULL,
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    status              doc_status NOT NULL DEFAULT 'draft',

    -- Внешний документ
    supplier_doc_number VARCHAR(100),
    supplier_doc_date   DATE,

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_receipts_supplier   ON receipt_documents(supplier_id);
CREATE INDEX idx_receipts_warehouse  ON receipt_documents(warehouse_id);
CREATE INDEX idx_receipts_status     ON receipt_documents(status);
CREATE INDEX idx_receipts_date       ON receipt_documents(doc_date DESC);

-- ============================================================
-- Таблица: receipt_lines
-- Строки документа приёмки
-- ============================================================
CREATE TABLE receipt_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    receipt_id          UUID NOT NULL REFERENCES receipt_documents(id) ON DELETE CASCADE,
    line_no             INTEGER NOT NULL,

    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity            NUMERIC(18,3) NOT NULL,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Партия (вводится кладовщиком или сканируется)
    lot_number          VARCHAR(100) NOT NULL,
    production_date     DATE,
    expiry_date         DATE,

    -- Размещение
    location_id         UUID NOT NULL REFERENCES storage_locations(id) ON DELETE RESTRICT,

    -- Цена
    unit_cost           NUMERIC(14,4),

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_receipt_line UNIQUE (receipt_id, line_no),
    CONSTRAINT chk_receipt_qty CHECK (quantity > 0)
);

CREATE INDEX idx_receipt_lines_receipt ON receipt_lines(receipt_id);
CREATE INDEX idx_receipt_lines_product ON receipt_lines(product_id);

-- ============================================================
-- Таблица: issue_documents
-- Документы списания (в производство / на продажу / брак)
-- ============================================================
CREATE TABLE issue_documents (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_number          VARCHAR(50) NOT NULL UNIQUE,
    doc_date            DATE NOT NULL DEFAULT CURRENT_DATE,
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    status              doc_status NOT NULL DEFAULT 'draft',

    -- Тип списания
    issue_reason        VARCHAR(50) NOT NULL,               -- production, sale, scrap, adjustment
    production_order_id UUID,                               -- FK добавится в Промте 7
    customer_id         UUID REFERENCES customers(id) ON DELETE SET NULL,

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_issues_warehouse ON issue_documents(warehouse_id);
CREATE INDEX idx_issues_status    ON issue_documents(status);
CREATE INDEX idx_issues_date      ON issue_documents(doc_date DESC);

-- ============================================================
-- Таблица: issue_lines
-- Строки документа списания — с указанием конкретных партий
-- ============================================================
CREATE TABLE issue_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id            UUID NOT NULL REFERENCES issue_documents(id) ON DELETE CASCADE,
    line_no             INTEGER NOT NULL,

    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    lot_id              UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    quantity            NUMERIC(18,3) NOT NULL,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_issue_line UNIQUE (issue_id, line_no),
    CONSTRAINT chk_issue_qty CHECK (quantity > 0)
);

CREATE INDEX idx_issue_lines_issue   ON issue_lines(issue_id);
CREATE INDEX idx_issue_lines_product ON issue_lines(product_id);
CREATE INDEX idx_issue_lines_lot     ON issue_lines(lot_id);

-- ============================================================
-- Таблица: transfer_documents
-- Документы перемещения между складами/локациями
-- ============================================================
CREATE TABLE transfer_documents (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_number          VARCHAR(50) NOT NULL UNIQUE,
    doc_date            DATE NOT NULL DEFAULT CURRENT_DATE,
    status              doc_status NOT NULL DEFAULT 'draft',

    from_warehouse_id   UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    to_warehouse_id     UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    from_location_id    UUID REFERENCES storage_locations(id) ON DELETE SET NULL,
    to_location_id      UUID REFERENCES storage_locations(id) ON DELETE SET NULL,

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT chk_transfer_wh CHECK (from_warehouse_id != to_warehouse_id)
);

CREATE INDEX idx_transfers_from_wh ON transfer_documents(from_warehouse_id);
CREATE INDEX idx_transfers_to_wh   ON transfer_documents(to_warehouse_id);
CREATE INDEX idx_transfers_status  ON transfer_documents(status);

-- ============================================================
-- Таблица: transfer_lines
-- ============================================================
CREATE TABLE transfer_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id         UUID NOT NULL REFERENCES transfer_documents(id) ON DELETE CASCADE,
    line_no             INTEGER NOT NULL,

    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    lot_id              UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    quantity            NUMERIC(18,3) NOT NULL,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    from_location_id    UUID NOT NULL REFERENCES storage_locations(id) ON DELETE RESTRICT,
    to_location_id      UUID NOT NULL REFERENCES storage_locations(id) ON DELETE RESTRICT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_transfer_line UNIQUE (transfer_id, line_no),
    CONSTRAINT chk_transfer_qty CHECK (quantity > 0),
    CONSTRAINT chk_transfer_loc CHECK (from_location_id != to_location_id)
);

CREATE INDEX idx_transfer_lines_transfer ON transfer_lines(transfer_id);
CREATE INDEX idx_transfer_lines_lot      ON transfer_lines(lot_id);

-- ============================================================
-- Таблица: count_sheets
-- Инвентаризационные описи
-- ============================================================
CREATE TABLE count_sheets (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doc_number          VARCHAR(50) NOT NULL UNIQUE,
    doc_date            DATE NOT NULL DEFAULT CURRENT_DATE,
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    location_id         UUID REFERENCES storage_locations(id) ON DELETE SET NULL,
    status              doc_status NOT NULL DEFAULT 'draft',

    -- Тип инвентаризации
    count_type          VARCHAR(20) NOT NULL DEFAULT 'full',  -- full, partial, cycle
    product_id          UUID REFERENCES products(id) ON DELETE SET NULL, -- Для partial: конкретный продукт

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_counts_warehouse ON count_sheets(warehouse_id);
CREATE INDEX idx_counts_status    ON count_sheets(status);

-- ============================================================
-- Таблица: count_lines
-- Строки инвентаризации: фактический vs расчётный остаток
-- ============================================================
CREATE TABLE count_lines (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    count_id            UUID NOT NULL REFERENCES count_sheets(id) ON DELETE CASCADE,
    line_no             INTEGER NOT NULL,

    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    lot_id              UUID REFERENCES stock_lots(id) ON DELETE SET NULL,
    location_id         UUID NOT NULL REFERENCES storage_locations(id) ON DELETE RESTRICT,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    qty_expected        NUMERIC(18,3) NOT NULL,              -- По системе
    qty_counted         NUMERIC(18,3),                       -- Фактически посчитано (NULL = ещё не посчитано)
    qty_variance        NUMERIC(18,3) GENERATED ALWAYS AS (
        COALESCE(qty_counted, 0) - qty_expected
    ) STORED,

    counted_at          TIMESTAMPTZ,
    counted_by          VARCHAR(255),

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_count_line UNIQUE (count_id, line_no)
);

CREATE INDEX idx_count_lines_count    ON count_lines(count_id);
CREATE INDEX idx_count_lines_product  ON count_lines(product_id);
CREATE INDEX idx_count_lines_variance ON count_lines(qty_variance) WHERE qty_variance != 0;

-- ============================================================
-- Триггеры: автообновление updated_at
-- ============================================================
CREATE TRIGGER trg_stock_lots_updated       BEFORE UPDATE ON stock_lots       FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_stock_balances_updated   BEFORE UPDATE ON stock_balances   FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_receipt_docs_updated     BEFORE UPDATE ON receipt_documents FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_receipt_lines_updated    BEFORE UPDATE ON receipt_lines    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_issue_docs_updated       BEFORE UPDATE ON issue_documents  FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_issue_lines_updated      BEFORE UPDATE ON issue_lines      FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_transfer_docs_updated    BEFORE UPDATE ON transfer_documents FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_transfer_lines_updated   BEFORE UPDATE ON transfer_lines   FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_count_sheets_updated     BEFORE UPDATE ON count_sheets     FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_count_lines_updated      BEFORE UPDATE ON count_lines      FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

-- ============================================================
-- Триггер: авто-статус партии при истечении срока
-- Плановое обновление через pg_cron (ежедневно):
--   SELECT fn_expire_lots();
-- ============================================================
CREATE OR REPLACE FUNCTION fn_expire_lots()
RETURNS INTEGER AS $$
DECLARE
    affected INTEGER;
BEGIN
    UPDATE stock_lots
    SET status = 'expired',
        updated_at = now(),
        updated_by = 'system_cron'
    WHERE expiry_date < CURRENT_DATE
      AND status = 'active';
    GET DIAGNOSTICS affected = ROW_COUNT;
    RETURN affected;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- Триггерная функция: пересчёт stock_balances при движении
-- Вызывается AFTER INSERT на stock_movements
-- ============================================================
CREATE OR REPLACE FUNCTION fn_update_balance_on_movement()
RETURNS TRIGGER AS $$
DECLARE
    bal_warehouse_id UUID;
    bal_location_id  UUID;
    delta            NUMERIC(18,3);
BEGIN
    -- Определяем склад и локацию для баланса
    -- Для прихода: to_warehouse / to_location
    -- Для расхода: from_warehouse / from_location
    -- Для перемещения: две записи (transfer_in + transfer_out)

    IF NEW.movement_type IN ('receipt', 'production_in', 'transfer_in', 'adjustment_in', 'return_in') THEN
        bal_warehouse_id := NEW.to_warehouse_id;
        bal_location_id  := NEW.to_location_id;
        delta := NEW.quantity;
    ELSIF NEW.movement_type IN ('issue', 'transfer_out', 'adjustment_out', 'scrap') THEN
        bal_warehouse_id := NEW.from_warehouse_id;
        bal_location_id  := NEW.from_location_id;
        delta := -NEW.quantity;
    ELSE
        RETURN NEW;
    END IF;

    -- UPSERT баланса
    INSERT INTO stock_balances (product_id, warehouse_id, location_id, uom_id, qty_on_hand, last_movement_at)
    VALUES (NEW.product_id, bal_warehouse_id, bal_location_id, NEW.uom_id, delta, NEW.created_at)
    ON CONFLICT (product_id, warehouse_id, location_id)
    DO UPDATE SET
        qty_on_hand = stock_balances.qty_on_hand + delta,
        last_movement_at = NEW.created_at,
        updated_at = now();

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_movement_update_balance
    AFTER INSERT ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION fn_update_balance_on_movement();

-- ============================================================
-- Триггерная функция: обновление qty_available в stock_lots
-- при списании/резервировании
-- ============================================================
CREATE OR REPLACE FUNCTION fn_update_lot_on_movement()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.lot_id IS NULL THEN
        RETURN NEW;
    END IF;

    IF NEW.movement_type IN ('receipt', 'production_in', 'return_in', 'adjustment_in') THEN
        -- Приход увеличивает доступный остаток партии
        UPDATE stock_lots
        SET qty_available = qty_available + NEW.quantity,
            qty_received = CASE WHEN qty_received = 0 THEN NEW.quantity ELSE qty_received END,
            updated_at = now()
        WHERE id = NEW.lot_id;

    ELSIF NEW.movement_type IN ('issue', 'transfer_out', 'scrap', 'adjustment_out') THEN
        -- Расход уменьшает доступный остаток партии
        UPDATE stock_lots
        SET qty_available = qty_available - NEW.quantity,
            status = CASE WHEN qty_available - NEW.quantity <= 0 THEN 'depleted' ELSE status END,
            updated_at = now()
        WHERE id = NEW.lot_id;

    ELSIF NEW.movement_type = 'transfer_in' THEN
        -- Перемещение в: партия уже создана в новой локации (или будет создана)
        -- Обрабатывается в use-case, не в триггере
        NULL;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_movement_update_lot
    AFTER INSERT ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION fn_update_lot_on_movement();