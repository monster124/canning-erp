-- ============================================================
-- БД Тенанта: Отчёты — views и materialized views
-- ============================================================

-- pg_trgm уже создан в 0001_init
-- Создаём расширение для генерации UUID если ещё нет
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ============================================================
-- View: v_stock_balances_report
-- Остатки на складах с развёрнутой информацией о продуктах
-- ============================================================
CREATE OR REPLACE VIEW v_stock_balances_report AS
SELECT
    b.id                          AS balance_id,
    b.product_id,
    p.sku,
    p.barcode,
    p.name                        AS product_name,
    p.product_type,
    p.shelf_life_days,
    p.storage_temp_class,
    b.warehouse_id,
    w.code                        AS warehouse_code,
    w.name                        AS warehouse_name,
    w.warehouse_type,
    b.location_id,
    sl.code                       AS location_code,
    sl.location_type,
    sl.temp_class,
    b.uom_id,
    u.symbol                      AS uom_symbol,
    b.qty_on_hand,
    b.qty_reserved,
    b.qty_available,
    b.last_movement_at,
    p.status                      AS product_status
FROM stock_balances b
JOIN products p           ON p.id = b.product_id
JOIN warehouses w         ON w.id = b.warehouse_id
JOIN storage_locations sl ON sl.id = b.location_id
JOIN uom_units u          ON u.id = b.uom_id;

-- ============================================================
-- View: v_fefo_expiry_triage
-- FEFO-триаж: все активные партии с классификацией срочности
-- ============================================================
CREATE OR REPLACE VIEW v_fefo_expiry_triage AS
SELECT
    sl.id,
    sl.lot_number,
    sl.product_id,
    p.sku,
    p.name                        AS product_name,
    p.product_type,
    sl.warehouse_id,
    w.code                        AS warehouse_code,
    w.name                        AS warehouse_name,
    sl.location_id,
    loc.code                      AS location_code,
    sl.qty_available,
    sl.qty_reserved,
    sl.uom_id,
    u.symbol                      AS uom_symbol,
    sl.production_date,
    sl.expiry_date,
    sl.received_at,
    sl.status                     AS lot_status,
    -- Классификация срочности
    CASE
        WHEN sl.expiry_date IS NULL THEN 'no_expiry'
        WHEN sl.expiry_date < CURRENT_DATE THEN 'expired'
        WHEN sl.expiry_date <= CURRENT_DATE + INTERVAL '3 days' THEN 'critical'
        WHEN sl.expiry_date <= CURRENT_DATE + INTERVAL '7 days' THEN 'urgent'
        WHEN sl.expiry_date <= CURRENT_DATE + INTERVAL '30 days' THEN 'warning'
        ELSE 'normal'
    END                           AS triage_level,
    -- Дней до истечения
    CASE
        WHEN sl.expiry_date IS NULL THEN NULL
        ELSE sl.expiry_date - CURRENT_DATE
    END                           AS days_until_expiry,
    -- Стоимость (если есть unit_cost из последнего прихода)
    COALESCE(
        (SELECT sm.unit_cost
         FROM stock_movements sm
         WHERE sm.lot_id = sl.id AND sm.unit_cost IS NOT NULL
         ORDER BY sm.created_at DESC LIMIT 1),
        0
    )                             AS unit_cost,
    -- Сумма стоимости остатка
    sl.qty_available * COALESCE(
        (SELECT sm.unit_cost
         FROM stock_movements sm
         WHERE sm.lot_id = sl.id AND sm.unit_cost IS NOT NULL
         ORDER BY sm.created_at DESC LIMIT 1),
        0
    )                             AS stock_value
FROM stock_lots sl
JOIN products p    ON p.id = sl.product_id
JOIN warehouses w  ON w.id = sl.warehouse_id
JOIN storage_locations loc ON loc.id = sl.location_id
JOIN uom_units u   ON u.id = sl.uom_id
WHERE sl.status IN ('active', 'expired')
  AND sl.qty_available > 0
ORDER BY
    CASE
        WHEN sl.expiry_date IS NULL THEN 999999
        ELSE sl.expiry_date - CURRENT_DATE
    END ASC;

-- ============================================================
-- View: v_production_summary
-- Сводка производства по дням
-- ============================================================
CREATE OR REPLACE VIEW v_production_summary AS
SELECT
    po.id,
    po.order_number,
    po.order_date,
    po.product_id,
    p.sku,
    p.name                        AS product_name,
    po.planned_qty,
    po.actual_qty,
    po.scrap_qty,
    po.uom_id,
    u.symbol                      AS uom_symbol,
    po.status,
    po.priority,
    po.actual_start_date,
    po.actual_end_date,
    po.customer_id,
    c.name                        AS customer_name,
    -- Выход (%)
    CASE
        WHEN po.planned_qty > 0 AND po.actual_qty > 0
        THEN ROUND((po.actual_qty / po.planned_qty) * 100, 2)
        ELSE NULL
    END                           AS yield_pct,
    -- Длительность (дней)
    CASE
        WHEN po.actual_start_date IS NOT NULL AND po.actual_end_date IS NOT NULL
        THEN po.actual_end_date - po.actual_start_date
        ELSE NULL
    END                           AS duration_days,
    -- Количество операций
    (SELECT count(*) FROM production_operations WHERE order_id = po.id) AS operation_count,
    -- Количество завершённых операций
    (SELECT count(*) FROM production_operations WHERE order_id = po.id AND status = 'completed') AS completed_ops,
    -- Количество QC-проверок
    (SELECT count(*) FROM quality_checks WHERE order_id = po.id) AS qc_count,
    -- Количество failed QC
    (SELECT count(*) FROM quality_checks WHERE order_id = po.id AND result = 'fail') AS qc_fail_count
FROM production_orders po
JOIN products p   ON p.id = po.product_id
JOIN uom_units u  ON u.id = po.uom_id
LEFT JOIN customers c ON c.id = po.customer_id;

-- ============================================================
-- View: v_mrp_deficit
-- Дефицит сырья: чистая потребность из последнего MRP-прогона
-- ============================================================
CREATE OR REPLACE VIEW v_mrp_deficit AS
SELECT
    req.product_id,
    p.sku,
    p.name                        AS product_name,
    p.product_type,
    req.uom_id,
    u.symbol                      AS uom_symbol,
    -- Суммарная потребность
    SUM(req.gross_qty)            AS total_gross_qty,
    SUM(req.on_hand_qty)          AS total_on_hand,
    SUM(req.incoming_qty)         AS total_incoming,
    SUM(req.reserved_qty)         AS total_reserved,
    SUM(req.net_qty)              AS total_net_qty,
    -- Минимальная дата потребности
    MIN(req.need_by_date)         AS earliest_need_date,
    -- Количество заказов-источников
    COUNT(DISTINCT req.source_order_id) AS source_order_count,
    -- Рекомендация (если есть)
    rec.supplier_id,
    s.name                        AS supplier_name,
    rec.rounded_order_qty,
    rec.unit_price,
    rec.total_cost,
    rec.lead_time_days,
    rec.latest_order_date,
    rec.suggested_order_date,
    rec.status                    AS recommendation_status
FROM mrp_requirements req
JOIN mrp_runs run    ON run.id = req.run_id
JOIN products p      ON p.id = req.product_id
JOIN uom_units u     ON u.id = req.uom_id
LEFT JOIN mrp_recommendations rec ON rec.run_id = req.run_id AND rec.product_id = req.product_id
LEFT JOIN suppliers s ON s.id = rec.supplier_id
WHERE run.status = 'completed'       -- Только последний завершённый прогон
  AND req.net_qty > 0                 -- Только дефицит
GROUP BY
    req.product_id, p.sku, p.name, p.product_type,
    req.uom_id, u.symbol,
    rec.supplier_id, s.name, rec.rounded_order_qty,
    rec.unit_price, rec.total_cost, rec.lead_time_days,
    rec.latest_order_date, rec.suggested_order_date, rec.status;

-- ============================================================
-- Materialized View: v_mv_daily_production_stats
-- Ежедневная статистика производства (обновляется по расписанию)
-- ============================================================
CREATE MATERIALIZED VIEW mv_daily_production_stats AS
SELECT
    date_trunc('day', po.order_date)::date AS stat_date,
    po.status,
    count(*)                              AS order_count,
    SUM(po.planned_qty)                   AS total_planned_qty,
    SUM(po.actual_qty)                    AS total_actual_qty,
    SUM(po.scrap_qty)                     AS total_scrap_qty,
    AVG(
        CASE
            WHEN po.planned_qty > 0 AND po.actual_qty > 0
            THEN (po.actual_qty / po.planned_qty) * 100
            ELSE NULL
        END
    )                                     AS avg_yield_pct
FROM production_orders po
GROUP BY date_trunc('day', po.order_date)::date, po.status
ORDER BY stat_date DESC;

CREATE UNIQUE INDEX idx_mv_daily_prod_stats_date_status
    ON mv_daily_production_stats(stat_date, status);

-- ============================================================
-- Функция обновления materialized view (для pg_cron)
-- ============================================================
CREATE OR REPLACE FUNCTION fn_refresh_production_stats()
RETURNS void AS $$
BEGIN
    REFRESH MATERIALIZED VIEW CONCURRENTLY mv_daily_production_stats;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- Таблица: report_definitions
-- Каталог отчётов (метаданные)
-- ============================================================
CREATE TABLE report_definitions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code            VARCHAR(50)  NOT NULL UNIQUE,
    name            VARCHAR(255) NOT NULL,
    description     TEXT,
    category        VARCHAR(50)  NOT NULL,           -- inventory, production, mrp, quality
    query_template  TEXT         NOT NULL,           -- SQL-шаблон с плейсхолдерами $1, $2...
    parameters      JSONB        NOT NULL DEFAULT '[]', -- Описание параметров
    supports_excel  BOOLEAN      NOT NULL DEFAULT true,
    supports_pdf    BOOLEAN      NOT NULL DEFAULT true,
    is_active       BOOLEAN      NOT NULL DEFAULT true,

    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by      VARCHAR(255) NOT NULL,
    updated_by      VARCHAR(255) NOT NULL
);

-- Seed: отчёты
INSERT INTO report_definitions (code, name, description, category, query_template, parameters, created_by, updated_by) VALUES
(
    'stock_balances',
    'Остатки на складах',
    'Текущие остатки по всем складам с фильтром по типу продукта',
    'inventory',
    'SELECT * FROM v_stock_balances_report WHERE ($1::text IS NULL OR product_type = $1::text) AND ($2::uuid IS NULL OR warehouse_id = $2::uuid) ORDER BY product_name',
    '[{"name":"product_type","type":"enum","required":false},{"name":"warehouse_id","type":"uuid","required":false}]'::jsonb,
    'system', 'system'
),
(
    'stock_movements',
    'Движения за период',
    'Все складские движения за указанный период',
    'inventory',
    'SELECT sm.*, p.sku, p.name FROM stock_movements sm JOIN products p ON p.id = sm.product_id WHERE sm.created_at >= $1::timestamptz AND sm.created_at <= $2::timestamptz AND ($3::uuid IS NULL OR sm.from_warehouse_id = $3::uuid OR sm.to_warehouse_id = $3::uuid) ORDER BY sm.created_at DESC',
    '[{"name":"date_from","type":"datetime","required":true},{"name":"date_to","type":"datetime","required":true},{"name":"warehouse_id","type":"uuid","required":false}]'::jsonb,
    'system', 'system'
),
(
    'fefo_expiry_triage',
    'FEFO-триаж по срокам годности',
    'Партии, отсортированные по срочности истечения срока годности',
    'inventory',
    'SELECT * FROM v_fefo_expiry_triage WHERE ($1::text IS NULL OR triage_level = $1::text) ORDER BY days_until_expiry ASC NULLS LAST',
    '[{"name":"triage_level","type":"enum","values":["expired","critical","urgent","warning","normal"],"required":false}]'::jsonb,
    'system', 'system'
),
(
    'production_summary',
    'Производство за период',
    'Сводка производственных заказов за период',
    'production',
    'SELECT * FROM v_production_summary WHERE order_date >= $1::date AND order_date <= $2::date AND ($3::text IS NULL OR status = $3::text) ORDER BY order_date DESC',
    '[{"name":"date_from","type":"date","required":true},{"name":"date_to","type":"date","required":true},{"name":"status","type":"enum","required":false}]'::jsonb,
    'system', 'system'
),
(
    'mrp_deficit',
    'Дефицит сырья (MRP)',
    'Чистая потребность в сырье из последнего MRP-прогона',
    'mrp',
    'SELECT * FROM v_mrp_deficit ORDER BY earliest_need_date ASC, total_net_qty DESC',
    '[]'::jsonb,
    'system', 'system'
);

-- ============================================================
-- Триггер: автообновление updated_at
-- ============================================================
CREATE TRIGGER trg_report_defs_updated BEFORE UPDATE ON report_definitions
    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();