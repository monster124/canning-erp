-- ============================================================
-- БД Тенанта: Производственный модуль (MES)
-- ============================================================

-- ============================================================
-- ENUM-типы
-- ============================================================

-- Статус производственного заказа (state machine)
CREATE TYPE production_order_status AS ENUM (
    'draft',           -- Черновик
    'planned',         -- Запланирован (BOM зафиксирован, сырьё зарезервировано)
    'in_progress',     -- В работе (операции выполняются)
    'quality_check',   -- Контроль качества
    'completed',       -- Завершён (готовая продукция оприходована)
    'rejected',        -- Забракован
    'cancelled'        -- Отменён
);

-- Статус производственной операции
CREATE TYPE operation_status AS ENUM (
    'pending',         -- Ожидает начала
    'running',         -- Выполняется
    'completed',       -- Завершена
    'skipped',         -- Пропущена (по решению технолога)
    'failed'           -- Провалена (брак на этапе)
);

-- Тип производственной операции (специфика консервов)
CREATE TYPE operation_type AS ENUM (
    'preparation',     -- Подготовка сырья (мойка, очистка, инспекция)
    'blanching',       -- Бланшировка / термическая обработка
    'filling',         -- Фасовка в банки
    'sealing',         -- Укупорка / закатка
    'sterilization',   -- Стерилизация (автоклав)
    'cooling',         -- Охлаждение
    'labeling',        -- Маркировка / этикетирование
    'packaging',       -- Упаковка в короба / на паллеты
    'quality_control'  -- Контроль качества (встроенный)
);

-- Тип контроля качества
CREATE TYPE qc_check_type AS ENUM (
    'visual',          -- Визуальный осмотр
    'weight',          -- Контроль массы нетто
    'temperature',     -- Температурный режим
    'vacuum',          -- Контроль вакуума / герметичности
    'microbiological', -- Микробиологический анализ
    'chemical',        -- Химический анализ (кислотность, соль)
    'organoleptic'     -- Органолептическая оценка
);

-- Результат контроля качества
CREATE TYPE qc_result AS ENUM (
    'pass',
    'conditional',     -- Условно годен (с ограничениями)
    'fail'
);

-- Статус партии запуска
CREATE TYPE batch_status AS ENUM (
    'planned',
    'in_progress',
    'completed',
    'rejected',
    'on_hold'          -- Задержана (карантин)
);

-- ============================================================
-- Таблица: production_orders
-- ============================================================
CREATE TABLE production_orders (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number        VARCHAR(50)  NOT NULL UNIQUE,
    order_date          DATE         NOT NULL DEFAULT CURRENT_DATE,
    planned_start_date  DATE,
    planned_end_date    DATE,
    actual_start_date   DATE,
    actual_end_date     DATE,

    -- Продукт и количество
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    planned_qty         NUMERIC(18,3) NOT NULL,
    actual_qty          NUMERIC(18,3) NOT NULL DEFAULT 0,    -- Фактический выход
    scrap_qty           NUMERIC(18,3) NOT NULL DEFAULT 0,    -- Потери / брак
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Рецептура (фиксация версии на момент планирования)
    bom_version_id      UUID,                                -- FK добавлен ниже (после создания bom_versions в Промте 4)
    bom_snapshot        JSONB,                               -- Снимок BOM на момент планирования (для истории)

    -- Статус
    status              production_order_status NOT NULL DEFAULT 'draft',
    priority            INTEGER NOT NULL DEFAULT 5,          -- 1 (высший) — 10 (низший)

    -- Связь с заказом клиента (опционально)
    customer_id         UUID REFERENCES customers(id) ON DELETE SET NULL,
    customer_order_ref  VARCHAR(100),

    -- Списание сырья
    materials_consumed  BOOLEAN NOT NULL DEFAULT false,      -- Флаг: сырьё уже списано
    consumption_doc_id  UUID,                                -- Ссылка на issue_documents

    -- Оприходование готовой продукции
    receipt_doc_id      UUID,                                -- Ссылка на receipt_documents (production_in)

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT chk_order_qty CHECK (planned_qty > 0),
    CONSTRAINT chk_order_actual CHECK (actual_qty >= 0 AND scrap_qty >= 0)
);

CREATE INDEX idx_prod_orders_status     ON production_orders(status);
CREATE INDEX idx_prod_orders_product    ON production_orders(product_id);
CREATE INDEX idx_prod_orders_date       ON production_orders(planned_start_date);
CREATE INDEX idx_prod_orders_priority   ON production_orders(priority, planned_start_date);
CREATE INDEX idx_prod_orders_bom_ver    ON production_orders(bom_version_id) WHERE bom_version_id IS NOT NULL;

-- ============================================================
-- Таблица: production_batches
-- Партии запуска (один заказ может иметь несколько партий-запусков)
-- ============================================================
CREATE TABLE production_batches (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            UUID NOT NULL REFERENCES production_orders(id) ON DELETE CASCADE,
    batch_number        VARCHAR(50)  NOT NULL,               -- Номер партии (для маркировки)
    planned_qty         NUMERIC(18,3) NOT NULL,
    actual_qty          NUMERIC(18,3) NOT NULL DEFAULT 0,
    scrap_qty           NUMERIC(18,3) NOT NULL DEFAULT 0,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    status              batch_status NOT NULL DEFAULT 'planned',

    -- Срок годности партии (для FEFO при оприходовании)
    production_date     DATE,
    expiry_date         DATE,

    -- Склад готовой продукции (куда оприходовать)
    target_warehouse_id UUID REFERENCES warehouses(id) ON DELETE SET NULL,
    target_location_id  UUID REFERENCES storage_locations(id) ON DELETE SET NULL,

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_batch_number UNIQUE (batch_number),
    CONSTRAINT chk_batch_qty CHECK (planned_qty > 0)
);

CREATE INDEX idx_prod_batches_order   ON production_batches(order_id);
CREATE INDEX idx_prod_batches_status  ON production_batches(status);

-- ============================================================
-- Таблица: production_operations
-- Этапы производственного процесса
-- ============================================================
CREATE TABLE production_operations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            UUID NOT NULL REFERENCES production_orders(id) ON DELETE CASCADE,
    batch_id            UUID REFERENCES production_batches(id) ON DELETE SET NULL,
    sequence_no         INTEGER NOT NULL,                    -- Порядок выполнения
    operation_type      operation_type NOT NULL,
    name                VARCHAR(255) NOT NULL,
    description         TEXT,

    -- Время
    planned_duration_min INTEGER,                            -- Плановая длительность (мин)
    actual_start_at     TIMESTAMPTZ,
    actual_end_at       TIMESTAMPTZ,
    actual_duration_min INTEGER GENERATED ALWAYS AS (
        CASE
            WHEN actual_start_at IS NOT NULL AND actual_end_at IS NOT NULL
            THEN EXTRACT(EPOCH FROM (actual_end_at - actual_start_at)) / 60
            ELSE NULL
        END
    ) STORED,

    -- Параметры (для стерилизации и др.)
    parameters          JSONB NOT NULL DEFAULT '{}',         -- {"temp": 121, "pressure": 2.2, "time_min": 30}

    -- Списание сырья
    materials_consumed  BOOLEAN NOT NULL DEFAULT false,
    consumption_doc_id  UUID,                                -- FK → issue_documents

    -- Выход и потери
    input_qty           NUMERIC(18,3),                       -- Сколько поступило на этап
    output_qty          NUMERIC(18,3),                       -- Сколько вышло с этапа
    scrap_qty           NUMERIC(18,3) NOT NULL DEFAULT 0,
    yield_pct           NUMERIC(6,3) GENERATED ALWAYS AS (
        CASE
            WHEN input_qty IS NOT NULL AND input_qty > 0 AND output_qty IS NOT NULL
            THEN (output_qty / input_qty) * 100
            ELSE NULL
        END
    ) STORED,

    -- Статус
    status              operation_status NOT NULL DEFAULT 'pending',
    skip_reason         VARCHAR(255),                        -- Причина пропуска

    -- Исполнитель
    operator_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    operator_name       VARCHAR(255),                        -- Имя на момент операции (историчность)

    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_operation_seq UNIQUE (order_id, sequence_no),
    CONSTRAINT chk_operation_qty CHECK (scrap_qty >= 0)
);

CREATE INDEX idx_prod_ops_order    ON production_operations(order_id, sequence_no);
CREATE INDEX idx_prod_ops_batch    ON production_operations(batch_id);
CREATE INDEX idx_prod_ops_status   ON production_operations(status);
CREATE INDEX idx_prod_ops_type     ON production_operations(operation_type);

-- ============================================================
-- Таблица: material_consumptions
-- Журнал списания сырья по операциям/заказам
-- Связывает производственную операцию с FEFO-аллокациями
-- ============================================================
CREATE TABLE material_consumptions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            UUID NOT NULL REFERENCES production_orders(id) ON DELETE RESTRICT,
    operation_id        UUID REFERENCES production_operations(id) ON DELETE SET NULL,
    batch_id            UUID REFERENCES production_batches(id) ON DELETE SET NULL,

    -- Что списано
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    lot_id              UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    quantity            NUMERIC(18,3) NOT NULL,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Документ-основание
    issue_doc_id        UUID REFERENCES issue_documents(id) ON DELETE SET NULL,
    movement_id         BIGINT,                              -- Ссылка на stock_movements.id

    -- Тип списания
    consumption_type    VARCHAR(20) NOT NULL DEFAULT 'standard', -- standard, adjustment, rework
    reason              VARCHAR(255),

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,

    CONSTRAINT chk_consumption_qty CHECK (quantity > 0)
);

CREATE INDEX idx_consumptions_order     ON material_consumptions(order_id);
CREATE INDEX idx_consumptions_operation ON material_consumptions(operation_id);
CREATE INDEX idx_consumptions_product   ON material_consumptions(product_id);
CREATE INDEX idx_consumptions_lot       ON material_consumptions(lot_id);

-- ============================================================
-- Таблица: quality_checks
-- Контроль качества по операциям и партиям
-- ============================================================
CREATE TABLE quality_checks (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            UUID NOT NULL REFERENCES production_orders(id) ON DELETE CASCADE,
    batch_id            UUID REFERENCES production_batches(id) ON DELETE SET NULL,
    operation_id        UUID REFERENCES production_operations(id) ON DELETE SET NULL,

    -- Что проверяется
    check_type          qc_check_type NOT NULL,
    name                VARCHAR(255) NOT NULL,

    -- Результат
    result              qc_result NOT NULL,
    measured_value      NUMERIC(14,4),                       -- Измеренное значение
    unit                VARCHAR(20),                         -- "°C", "g", "%", "kPa"
    spec_min            NUMERIC(14,4),                       -- Спецификация: минимум
    spec_max            NUMERIC(14,4),                       -- Спецификация: максимум
    spec_target         NUMERIC(14,4),                       -- Целевое значение

    -- Оценка
    is_within_spec      BOOLEAN GENERATED ALWAYS AS (
        CASE
            WHEN measured_value IS NULL THEN NULL
            WHEN spec_min IS NOT NULL AND measured_value < spec_min THEN false
            WHEN spec_max IS NOT NULL AND measured_value > spec_max THEN false
            ELSE true
        END
    ) STORED,

    -- Детали
    checked_by          VARCHAR(255) NOT NULL,
    checked_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    notes               TEXT,
    attachment_path     VARCHAR(500),                        -- Фото / скан протокола

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,

    CONSTRAINT chk_qc_spec CHECK (
        spec_min IS NULL OR spec_max IS NULL OR spec_min <= spec_max
    )
);

CREATE INDEX idx_qc_order      ON quality_checks(order_id);
CREATE INDEX idx_qc_batch      ON quality_checks(batch_id);
CREATE INDEX idx_qc_operation  ON quality_checks(operation_id);
CREATE INDEX idx_qc_result     ON quality_checks(result);
CREATE INDEX idx_qc_type       ON quality_checks(check_type);

-- ============================================================
-- Таблица: production_order_events
-- Журнал смены статусов (state machine audit trail)
-- ============================================================
CREATE TABLE production_order_events (
    id                  BIGSERIAL PRIMARY KEY,
    order_id            UUID NOT NULL REFERENCES production_orders(id) ON DELETE CASCADE,
    from_status         production_order_status,
    to_status           production_order_status NOT NULL,
    event_type          VARCHAR(50) NOT NULL,                -- plan, start, complete, reject, cancel, rework
    performed_by        VARCHAR(255) NOT NULL,
    details             JSONB,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_order_events_order ON production_order_events(order_id, created_at DESC);

-- ============================================================
-- Триггеры: автообновление updated_at
-- ============================================================
CREATE TRIGGER trg_prod_orders_updated    BEFORE UPDATE ON production_orders    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_prod_batches_updated   BEFORE UPDATE ON production_batches   FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_prod_ops_updated       BEFORE UPDATE ON production_operations FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

-- ============================================================
-- Триггер: авто-расчёт expiry_date для batch
-- При создании/изменении batch: expiry = production_date + product.shelf_life_days
-- ============================================================
CREATE OR REPLACE FUNCTION fn_calc_batch_expiry()
RETURNS TRIGGER AS $$
DECLARE
    shelf_life INTEGER;
BEGIN
    IF NEW.production_date IS NOT NULL THEN
        SELECT shelf_life_days INTO shelf_life
        FROM products WHERE id = (
            SELECT product_id FROM production_orders WHERE id = NEW.order_id
        );

        IF shelf_life IS NOT NULL THEN
            NEW.expiry_date = NEW.production_date + (shelf_life || ' days')::interval;
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_batch_calc_expiry
    BEFORE INSERT OR UPDATE OF production_date ON production_batches
    FOR EACH ROW EXECUTE FUNCTION fn_calc_batch_expiry();

-- ============================================================
-- Seed: шаблоны операций (для автогенерации при создании заказа)
-- ============================================================
CREATE TABLE operation_templates (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_type        product_type NOT NULL,               -- finished_good / semi_finished
    operation_type      operation_type NOT NULL,
    sequence_no         INTEGER NOT NULL,
    name                VARCHAR(255) NOT NULL,
    description         TEXT,
    planned_duration_min INTEGER,
    default_parameters  JSONB NOT NULL DEFAULT '{}',

    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_op_template UNIQUE (product_type, operation_type, sequence_no)
);

-- Шаблоны для консервного производства
INSERT INTO operation_templates (product_type, operation_type, sequence_no, name, description, planned_duration_min, default_parameters, created_by, updated_by) VALUES
    ('finished_good', 'preparation',    10, 'Подготовка сырья',     'Мойка, очистка, инспекция сырья', 60,  '{"water_temp_c": 15}', 'system', 'system'),
    ('finished_good', 'blanching',      20, 'Бланшировка',          'Термическая обработка для инактивации ферментов', 30, '{"temp_c": 95, "time_min": 5}', 'system', 'system'),
    ('finished_good', 'filling',        30, 'Фасовка',              'Заполнение банок продуктом', 45, '{"target_weight_g": 320, "tolerance_g": 5}', 'system', 'system'),
    ('finished_good', 'sealing',        40, 'Укупорка',              'Закатка крышек, контроль герметичности', 20, '{"vacuum_kpa": 35}', 'system', 'system'),
    ('finished_good', 'sterilization',  50, 'Стерилизация',         'Термическая стерилизация в автоклаве', 90, '{"temp_c": 121, "time_min": 30, "pressure_atm": 2.2}', 'system', 'system'),
    ('finished_good', 'cooling',        60, 'Охлаждение',           'Контролируемое охлаждение после стерилизации', 40, '{"target_temp_c": 40}', 'system', 'system'),
    ('finished_good', 'labeling',       70, 'Маркировка',           'Нанесение этикетки, проверка читаемости', 15, '{}', 'system', 'system'),
    ('finished_good', 'packaging',      80, 'Упаковка',             'Упаковка в короба, укладка на паллеты', 30, '{"box_capacity": 12, "pallet_capacity": 960}', 'system', 'system'),
    ('finished_good', 'quality_control',90, 'Контроль качества',    'Финальный контроль качества партии', 20, '{}', 'system', 'system');