-- ============================================================
-- БД Тенанта: MRP — Material Requirements Planning
-- ============================================================

-- ============================================================
-- ENUM-типы
-- ============================================================

-- Статус MRP-прогона
CREATE TYPE mrp_run_status AS ENUM (
    'running',          -- В процессе расчёта
    'completed',        -- Завершён успешно
    'failed',           -- Ошибка
    'superseded'        -- Заменён более новым прогоном
);

-- Тип требования
CREATE TYPE requirement_type AS ENUM (
    'gross',            -- Валовая потребность (из BOM explosion)
    'net'               -- Чистая потребность (после вычета остатков)
);

-- Источник спроса
CREATE TYPE demand_source AS ENUM (
    'production_order', -- Производственный заказ
    'safety_stock',     -- Пополнение неснижаемого остатка
    'manual'            -- Ручной ввод
);

-- Статус рекомендации к закупке
CREATE TYPE recommendation_status AS ENUM (
    'draft',            -- Создана, ожидает решения закупщика
    'approved',         -- Утверждена → превращена в заказ поставщику
    'rejected',         -- Отклонена закупщиком
    'auto_approved'     -- Автоутверждение (по правилам)
);

-- ============================================================
-- Таблица: mrp_runs
-- Заголовок MRP-прогона (версионность)
-- ============================================================
CREATE TABLE mrp_runs (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_number          VARCHAR(50)  NOT NULL UNIQUE,
    run_date            TIMESTAMPTZ  NOT NULL DEFAULT now(),

    -- Параметры прогона
    planning_horizon_days INTEGER NOT NULL DEFAULT 30,    -- Горизонт планирования (дней)
    planned_from_date  DATE NOT NULL,
    planned_to_date    DATE NOT NULL,

    -- Фильтр (какие заказы включены)
    include_status_list TEXT[] NOT NULL DEFAULT ARRAY['planned', 'in_progress'],

    -- Параметры по умолчанию
    default_safety_stock_days INTEGER NOT NULL DEFAULT 3,
    default_near_expiry_days  INTEGER NOT NULL DEFAULT 7,

    -- Статус
    status              mrp_run_status NOT NULL DEFAULT 'running',
    started_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at        TIMESTAMPTZ,
    duration_ms         BIGINT,

    -- Статистика
    orders_processed    INTEGER NOT NULL DEFAULT 0,
    products_calculated INTEGER NOT NULL DEFAULT 0,
    recommendations_generated INTEGER NOT NULL DEFAULT 0,
    total_value         NUMERIC(14,2) NOT NULL DEFAULT 0,

    -- Ошибка (если failed)
    error_message       TEXT,

    -- Снимок параметров (для воспроизводимости)
    parameters_snapshot JSONB NOT NULL DEFAULT '{}',

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_mrp_runs_date    ON mrp_runs(run_date DESC);
CREATE INDEX idx_mrp_runs_status  ON mrp_runs(status);

-- ============================================================
-- Таблица: mrp_requirements
-- Детализированная потребность по каждому продукту
-- (одна строка = один продукт × одна дата потребности)
-- ============================================================
CREATE TABLE mrp_requirements (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id              UUID NOT NULL REFERENCES mrp_runs(id) ON DELETE CASCADE,

    -- Продукт
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Уровень BOM
    bom_level           INTEGER NOT NULL,               -- 0 = ГП, 1 = прямое сырьё, 2 = субкомпоненты
    parent_product_id   UUID REFERENCES products(id) ON DELETE SET NULL,

    -- Потребность
    requirement_type    requirement_type NOT NULL,      -- gross / net
    gross_qty           NUMERIC(18,3) NOT NULL DEFAULT 0,
    on_hand_qty         NUMERIC(18,3) NOT NULL DEFAULT 0,
    incoming_qty        NUMERIC(18,3) NOT NULL DEFAULT 0,
    reserved_qty        NUMERIC(18,3) NOT NULL DEFAULT 0,
    net_qty             NUMERIC(18,3) NOT NULL DEFAULT 0,

    -- Сроки
    need_by_date        DATE NOT NULL,                  -- Дата, к которой нужен материал
    earliest_order_date DATE,                           -- Самая ранняя дата заказа (need_by − lead_time)

    -- Источник спроса
    demand_source       demand_source NOT NULL,
    source_order_id     UUID REFERENCES production_orders(id) ON DELETE SET NULL,
    source_details      JSONB,                          -- Доп. инфо: {"order_number": "...", "operation": "..."}

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_mrp_req_run_product   ON mrp_requirements(run_id, product_id);
CREATE INDEX idx_mrp_req_run_date      ON mrp_requirements(run_id, need_by_date);
CREATE INDEX idx_mrp_req_net           ON mrp_requirements(run_id, net_qty) WHERE net_qty > 0;
CREATE INDEX idx_mrp_req_source        ON mrp_requirements(source_order_id);

-- ============================================================
-- Таблица: mrp_recommendations
-- Агрегированные рекомендации к закупке
-- (одна строка = один продукт × один поставщик × одна дата заказа)
-- ============================================================
CREATE TABLE mrp_recommendations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id              UUID NOT NULL REFERENCES mrp_runs(id) ON DELETE CASCADE,

    -- Продукт
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    -- Поставщик
    supplier_id         UUID REFERENCES suppliers(id) ON DELETE SET NULL,
    is_preferred_supplier BOOLEAN NOT NULL DEFAULT false,

    -- Потребность
    total_net_qty       NUMERIC(18,3) NOT NULL,         -- Суммарная чистая потребность
    safety_stock_qty    NUMERIC(18,3) NOT NULL DEFAULT 0,
    total_to_order      NUMERIC(18,3) NOT NULL,         -- С учётом safety stock

    -- Округление
    moq                 NUMERIC(18,3),                  -- Минимальная партия заказа
    order_multiple      NUMERIC(18,3) NOT NULL DEFAULT 1,
    rounded_order_qty   NUMERIC(18,3) NOT NULL,         -- После округления

    -- Сроки
    earliest_need_date  DATE NOT NULL,                  -- Самая ранняя дата потребности
    latest_order_date   DATE NOT NULL,                  -- Крайняя дата заказа (need − lead_time)
    suggested_order_date DATE NOT NULL,                 -- Рекомендуемая дата заказа
    lead_time_days      INTEGER NOT NULL DEFAULT 0,

    -- Стоимость
    unit_price          NUMERIC(14,4) NOT NULL,
    currency            VARCHAR(3) NOT NULL DEFAULT 'RUB',
    total_cost          NUMERIC(14,2) NOT NULL,

    -- Статус
    status              recommendation_status NOT NULL DEFAULT 'draft',

    -- Связь с заказом поставщику (после approval)
    purchase_order_id   UUID,

    -- Обоснование
    requirement_ids     UUID[],                         -- Ссылки на mrp_requirements
    notes               TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    approved_by         VARCHAR(255),
    approved_at         TIMESTAMPTZ
);

CREATE INDEX idx_mrp_rec_run_product   ON mrp_recommendations(run_id, product_id);
CREATE INDEX idx_mrp_rec_run_supplier  ON mrp_recommendations(run_id, supplier_id);
CREATE INDEX idx_mrp_rec_status        ON mrp_recommendations(status);
CREATE INDEX idx_mrp_rec_order_date    ON mrp_recommendations(suggested_order_date);
CREATE INDEX idx_mrp_rec_run_status    ON mrp_recommendations(run_id, status) WHERE status = 'draft';

-- ============================================================
-- Таблица: mrp_product_params
-- Параметры MRP по продуктам (переопределение глобальных)
-- ============================================================
CREATE TABLE mrp_product_params (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,

    -- Параметры планирования
    safety_stock_qty    NUMERIC(18,3) NOT NULL DEFAULT 0,  -- Неснижаемый остаток
    safety_stock_days   INTEGER,                             -- Или в днях (× avg_daily_consumption)
    reorder_point       NUMERIC(18,3),                       -- Точка заказа
    moq                 NUMERIC(18,3),                       -- Минимальная партия
    order_multiple      NUMERIC(18,3) NOT NULL DEFAULT 1,   -- Кратность заказа

    -- Источник поставки
    default_supplier_id UUID REFERENCES suppliers(id) ON DELETE SET NULL,
    lead_time_days      INTEGER NOT NULL DEFAULT 0,

    -- Стратегия
    lot_sizing_strategy VARCHAR(20) NOT NULL DEFAULT 'lot_for_lot', -- lot_for_lot, fixed_order, period_order
    fixed_order_qty     NUMERIC(18,3),                       -- Для fixed_order

    -- Аудит
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_mrp_params_product UNIQUE (product_id)
);

CREATE INDEX idx_mrp_params_supplier ON mrp_product_params(default_supplier_id);

-- ============================================================
-- Таблица: mrp_incoming_supplies
-- Ожидаемые поступления (заказы поставщикам, в производстве)
-- Кэшируется на момент MRP-прогона
-- ============================================================
CREATE TABLE mrp_incoming_supplies (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id              UUID NOT NULL REFERENCES mrp_runs(id) ON DELETE CASCADE,

    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    uom_id              UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,

    quantity            NUMERIC(18,3) NOT NULL,
    expected_date       DATE NOT NULL,

    source_type         VARCHAR(20) NOT NULL,               -- purchase_order, production_order, transfer
    source_id           UUID,
    source_ref          VARCHAR(100),

    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_mrp_incoming_run_product ON mrp_incoming_supplies(run_id, product_id);
CREATE INDEX idx_mrp_incoming_date        ON mrp_incoming_supplies(expected_date);

-- ============================================================
-- Триггеры: автообновление updated_at
-- ============================================================
CREATE TRIGGER trg_mrp_rec_updated       BEFORE UPDATE ON mrp_recommendations  FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_mrp_params_updated    BEFORE UPDATE ON mrp_product_params   FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

-- ============================================================
-- Триггер: суперседирование предыдущих прогонов
-- При завершении нового прогона (status → completed) все предыдущие
-- completed-прогоны помечаются как superseded
-- ============================================================
CREATE OR REPLACE FUNCTION fn_supersede_prev_runs()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status = 'completed' AND (OLD IS NULL OR OLD.status != 'completed') THEN
        UPDATE mrp_runs
        SET status = 'superseded'
        WHERE status = 'completed'
          AND id != NEW.id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_mrp_supersede
    AFTER INSERT OR UPDATE OF status ON mrp_runs
    FOR EACH ROW EXECUTE FUNCTION fn_supersede_prev_runs();