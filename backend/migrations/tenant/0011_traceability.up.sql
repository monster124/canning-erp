-- ============================================================
-- БД Тенанта: трассируемость партий (food safety / recall)
-- ============================================================

-- ============================================================
-- View: v_lot_traceability
--
-- Единый граф связей для обеих направлений трассировки.
-- Каждая строка = ребро графа:
--   (from_lot) ──[via order]──► (to_lot)
--
-- Ребра строятся из material_consumptions:
--   сырьё-партия → производственный заказ → ГП-партия
-- (ГП-партия связана с заказом через stock_lots.production_order_id)
--
-- Рекурсия нужна для полуфабрикатов: сырьё → ПФ-заказ → ПФ-партия
-- → ГП-заказ → ГП-партия. WITH RECURSIVE обходит цепочку любой
-- глубины (защита: level < 20).
-- ============================================================

CREATE OR REPLACE VIEW v_lot_traceability AS
WITH RECURSIVE trace_edges AS (
    -- ── Базовый уровень: прямые связи сырьё → ГП ──
    -- material_consumptions: что списано в заказ
    SELECT
        mc.lot_id                    AS from_lot_id,
        fg_lot.id                    AS to_lot_id,
        mc.order_id,
        1                            AS level,
        ARRAY[mc.lot_id, fg_lot.id]  AS path   -- защита от циклов
    FROM material_consumptions mc
    JOIN stock_lots fg_lot ON fg_lot.production_order_id = mc.order_id

    UNION

    -- ── Рекурсивный уровень: ГП-партия (как полуфабрикат)
    --    становится сырьём следующего заказа ──
    SELECT
        te.to_lot_id                 AS from_lot_id,
        next_fg_lot.id               AS to_lot_id,
        next_mc.order_id,
        te.level + 1,
        te.path || next_fg_lot.id
    FROM trace_edges te
    JOIN material_consumptions next_mc ON next_mc.lot_id = te.to_lot_id
    JOIN stock_lots next_fg_lot ON next_fg_lot.production_order_id = next_mc.order_id
    WHERE te.level < 20                          -- защита от бесконечной рекурсии
      AND NOT next_fg_lot.id = ANY(te.path)      -- защита от циклов
)
SELECT
    te.from_lot_id,
    fl.lot_number        AS from_lot_number,
    fl.product_id        AS from_product_id,
    fp.sku               AS from_sku,
    fp.name              AS from_product_name,
    fp.product_type      AS from_product_type,

    te.to_lot_id,
    tl.lot_number        AS to_lot_number,
    tl.product_id        AS to_product_id,
    tp.sku               AS to_sku,
    tp.name              AS to_product_name,
    tp.product_type      AS to_product_type,

    te.order_id,
    po.order_number,
    po.order_date,
    po.status            AS order_status,

    te.level             AS depth,

    -- Аудит
    mc_created.created_at AS consumed_at,
    mc_created.created_by AS consumed_by
FROM trace_edges te
JOIN stock_lots fl ON fl.id = te.from_lot_id
JOIN products fp   ON fp.id = fl.product_id
JOIN stock_lots tl ON tl.id = te.to_lot_id
JOIN products tp   ON tp.id = tl.product_id
JOIN production_orders po ON po.id = te.order_id
LEFT JOIN material_consumptions mc_created
    ON mc_created.order_id = te.order_id AND mc_created.lot_id = te.from_lot_id;

-- ============================================================
-- View: v_lot_shipments — отгрузки партий (для forward-конца)
-- issue_documents.customer_id через stock_movements
-- ============================================================

CREATE OR REPLACE VIEW v_lot_shipments AS
SELECT
    sm.lot_id,
    sl.lot_number,
    sl.product_id,
    p.sku,
    p.name              AS product_name,
    sm.quantity,
    sm.doc_id           AS issue_doc_id,
    idoc.doc_number     AS issue_doc_number,
    idoc.doc_date,
    idoc.customer_id,
    c.name              AS customer_name,
    c.contact_email     AS customer_email,
    sm.created_at       AS shipped_at
FROM stock_movements sm
JOIN stock_lots sl       ON sl.id = sm.lot_id
JOIN products p          ON p.id = sl.product_id
JOIN issue_documents idoc ON idoc.id = sm.doc_id
LEFT JOIN customers c    ON c.id = idoc.customer_id
WHERE sm.movement_type = 'issue'
  AND idoc.issue_reason = 'sale';

-- ============================================================
-- View: v_lot_suppliers — источники партий (для backward-начала)
-- ============================================================

CREATE OR REPLACE VIEW v_lot_suppliers AS
SELECT
    sl.id               AS lot_id,
    sl.lot_number,
    sl.product_id,
    p.sku,
    p.name              AS product_name,
    sl.supplier_id,
    s.name              AS supplier_name,
    s.contact_email     AS supplier_email,
    sl.supplier_lot,
    sl.quality_certificate,
    sl.received_at
FROM stock_lots sl
JOIN products p ON p.id = sl.product_id
LEFT JOIN suppliers s ON s.id = sl.supplier_id
WHERE sl.supplier_id IS NOT NULL;

-- ============================================================
-- Функция: fn_trace_forward — все достижимые ГП-партии + отгрузки
-- ============================================================

CREATE OR REPLACE FUNCTION fn_trace_forward(start_lot_id UUID)
RETURNS TABLE (
    lot_id UUID,
    lot_number VARCHAR,
    product_id UUID,
    sku VARCHAR,
    product_name VARCHAR,
    product_type product_type,
    depth INTEGER,
    order_number VARCHAR,
    order_id UUID,
    shipped_to_customer VARCHAR,
    customer_email VARCHAR,
    issue_doc_number VARCHAR,
    shipped_qty NUMERIC,
    shipped_date DATE
) AS $$
BEGIN
    RETURN QUERY
    WITH RECURSIVE reachable AS (
        -- Стартовая партия
        SELECT sl.id, 0 AS depth
        FROM stock_lots sl WHERE sl.id = start_lot_id

        UNION

        -- Расширение по рёбрам графа
        SELECT vlt.to_lot_id, r.depth + 1
        FROM reachable r
        JOIN v_lot_traceability vlt ON vlt.from_lot_id = r.id
        WHERE r.depth < 20
    )
    SELECT DISTINCT
        sl.id, sl.lot_number, sl.product_id, p.sku, p.name,
        p.product_type, r.depth,
        COALESCE(vlt.order_number, ''),
        COALESCE(vlt.order_id, sl.production_order_id),
        COALESCE(vls.customer_name, ''),
        COALESCE(vls.customer_email, ''),
        COALESCE(vls.issue_doc_number, ''),
        COALESCE(vls.shipped_qty, 0),
        COALESCE(vls.shipped_date, NULL)
    FROM reachable r
    JOIN stock_lots sl ON sl.id = r.id
    JOIN products p ON p.id = sl.product_id
    LEFT JOIN v_lot_traceability vlt ON vlt.to_lot_id = r.id
    LEFT JOIN v_lot_shipments vls ON vls.lot_id = r.id
    ORDER BY r.depth, sl.lot_number;
END;
$$ LANGUAGE plpgsql;

-- ============================================================
-- Функция: fn_trace_backward — все исходные партии + поставщики
-- ============================================================

CREATE OR REPLACE FUNCTION fn_trace_backward(start_lot_id UUID)
RETURNS TABLE (
    lot_id UUID,
    lot_number VARCHAR,
    product_id UUID,
    sku VARCHAR,
    product_name VARCHAR,
    product_type product_type,
    depth INTEGER,
    order_number VARCHAR,
    order_id UUID,
    supplier_name VARCHAR,
    supplier_email VARCHAR,
    supplier_lot VARCHAR,
    quality_certificate VARCHAR,
    received_at TIMESTAMPTZ
) AS $$
BEGIN
    RETURN QUERY
    WITH RECURSIVE reachable AS (
        SELECT sl.id, 0 AS depth
        FROM stock_lots sl WHERE sl.id = start_lot_id

        UNION

        SELECT vlt.from_lot_id, r.depth + 1
        FROM reachable r
        JOIN v_lot_traceability vlt ON vlt.to_lot_id = r.id
        WHERE r.depth < 20
    )
    SELECT DISTINCT
        sl.id, sl.lot_number, sl.product_id, p.sku, p.name,
        p.product_type, r.depth,
        COALESCE(vlt.order_number, ''),
        COALESCE(vlt.order_id, sl.production_order_id),
        COALESCE(vlsup.supplier_name, ''),
        COALESCE(vlsup.supplier_email, ''),
        COALESCE(vlsup.supplier_lot, ''),
        COALESCE(vlsup.quality_certificate, ''),
        vlsup.received_at
    FROM reachable r
    JOIN stock_lots sl ON sl.id = r.id
    JOIN products p ON p.id = sl.product_id
    LEFT JOIN v_lot_traceability vlt ON vlt.from_lot_id = r.id
    LEFT JOIN v_lot_suppliers vlsup ON vlsup.lot_id = r.id
    ORDER BY r.depth DESC, sl.lot_number;
END;
$$ LANGUAGE plpgsql;