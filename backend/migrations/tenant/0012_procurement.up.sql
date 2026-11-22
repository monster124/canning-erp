-- 0012: Procurement module (Purchase Orders), WAC-costing, PO↔receipt linkage,
--       MRP→PO integration. Part of canning-erp tenant schema.
BEGIN;

-- ════════════════════════════════════════════════════════════════
-- 1. Enum: статус заказа поставщику (6 значений)
-- ════════════════════════════════════════════════════════════════
CREATE TYPE po_status AS ENUM (
    'draft',      -- черновик
    'sent',       -- отправлен поставщику
    'confirmed', -- подтверждён поставщиком
    'received',   -- полностью принят
    'cancelled',  -- отменён
    'closed'      -- закрыт (частичная приёмка + ручное закрытие)
);

-- ════════════════════════════════════════════════════════════════
-- 2. Таблицы заказов
-- ════════════════════════════════════════════════════════════════

CREATE TABLE purchase_orders (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_number      VARCHAR(40) NOT NULL UNIQUE,
    supplier_id    UUID NOT NULL REFERENCES suppliers(id),
    status         po_status NOT NULL DEFAULT 'draft',
    expected_date  DATE,
    currency       CHAR(3) NOT NULL DEFAULT 'EUR',
    total_value    NUMERIC(14,2),
    notes          TEXT,
    created_by     VARCHAR(100) NOT NULL DEFAULT current_user,
    updated_by     VARCHAR(100) NOT NULL DEFAULT current_user,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE purchase_orders IS 'Заказы поставщику (создаются вручную или из MRP-approve)';

CREATE TABLE purchase_order_lines (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_id        UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    line_no      INT NOT NULL,
    product_id   UUID NOT NULL REFERENCES products(id),
    quantity     NUMERIC(14,3) NOT NULL CHECK (quantity > 0),
    uom_id       UUID NOT NULL REFERENCES uom_units(id),
    unit_price   NUMERIC(14,4) NOT NULL CHECK (unit_price >= 0),
    qty_received NUMERIC(14,3) NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- ПРИЁМКА НЕ МОЖЕТ ПРЕВЫШАТЬ ЗАКАЗ
    CONSTRAINT chk_po_line_receipts CHECK (qty_received <= quantity),
    CONSTRAINT uk_po_line UNIQUE (po_id, line_no)
);

CREATE INDEX idx_po_supplier ON purchase_orders(supplier_id);
CREATE INDEX idx_po_status  ON purchase_orders(status);
CREATE INDEX idx_pol_product ON purchase_order_lines(product_id);

-- ════════════════════════════════════════════════════════════════
-- 3. Связь существующих приходов с заказами (ALTER, не CREATE)
-- ════════════════════════════════════════════════════════════════

ALTER TABLE receipt_documents
    ADD COLUMN purchase_order_id UUID REFERENCES purchase_orders(id);

ALTER TABLE receipt_lines
    ADD COLUMN po_line_id UUID REFERENCES purchase_order_lines(id);

CREATE INDEX idx_receipt_doc_po ON receipt_documents(purchase_order_id);
CREATE INDEX idx_receipt_line_po_line ON receipt_lines(po_line_id);

-- ════════════════════════════════════════════════════════════════
-- 4. Триггер: отмена прихода → откат qty_received строки заказа
-- ════════════════════════════════════════════════════════════════

CREATE OR REPLACE FUNCTION fn_po_rollback_on_receipt_cancel()
RETURNS TRIGGER AS $$
BEGIN
    -- При отмене прихода (status → 'cancelled') возвращаем
    -- зачтённое количество в строку PO, чтобы заказ можно было
    -- дозакрыть другой поставкой.
    IF NEW.status = 'cancelled' AND OLD.status <> 'cancelled'
       AND NEW.purchase_order_id IS NOT NULL THEN
        UPDATE receipt_lines rl
           SET po_line_id = po_line_id  -- no-op guard
          WHERE rl.receipt_id = NEW.id;
        -- фактический откат делается через строки:
        UPDATE purchase_order_lines pol
           SET qty_received = pol.qty_received - rl.quantity,
               updated_at = now()
          FROM receipt_lines rl
         WHERE rl.receipt_id = NEW.id
           AND rl.po_line_id = pol.id
           AND pol.qty_received >= rl.quantity;  -- защита от ухода в минус
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_po_rollback_on_receipt_cancel ON receipt_documents;
CREATE TRIGGER trg_po_rollback_on_receipt_cancel
    BEFORE UPDATE OF status ON receipt_documents
    FOR EACH ROW
    EXECUTE FUNCTION fn_po_rollback_on_receipt_cancel();

-- ════════════════════════════════════════════════════════════════
-- 5. WAC: product_costs + функции расчёта себестоимости
-- ════════════════════════════════════════════════════════════════

CREATE TABLE product_costs (
    product_id  UUID NOT NULL REFERENCES products(id),
    lot_id      UUID REFERENCES stock_lots(id),
    movement_id UUID REFERENCES stock_movements(id),
    qty         NUMERIC(14,3) NOT NULL,
    unit_cost   NUMERIC(14,4) NOT NULL,
    -- WAC-аккумуляторы:
    wac_qty     NUMERIC(14,3) NOT NULL DEFAULT 0,  -- остаток по WAC-треку
    wac_value   NUMERIC(16,4) NOT NULL DEFAULT 0,  -- суммарная стоимость остатка
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, movement_id)
);

CREATE INDEX idx_product_costs_product ON product_costs(product_id, created_at);

-- fn_wac_fill_issue_cost: при списании (issue) проставляет unit_cost
-- из текущего WAC по продукту (BEFORE INSERT в stock_movements).
CREATE OR REPLACE FUNCTION fn_wac_fill_issue_cost()
RETURNS TRIGGER AS $$
DECLARE
    v_wac NUMERIC;
BEGIN
    IF NEW.direction = 'out' AND NEW.unit_cost IS NULL THEN
        SELECT COALESCE(
            -- WAC = стоимость остатка / остаток
            CASE WHEN wac_qty > 0 THEN wac_value / wac_qty END,
            0)
          INTO v_wac
          FROM product_costs
         WHERE product_id = NEW.product_id
         ORDER BY created_at DESC, movement_id DESC
         LIMIT 1;

        NEW.unit_cost := COALESCE(v_wac, 0);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- fn_wac_on_movement: пересчёт WAC-аккумуляторов после каждого движения.
-- Классика: 100@10 + 50@20 → WAC = (100*10 + 50*20)/150 = 13.33
CREATE OR REPLACE FUNCTION fn_wac_on_movement()
RETURNS TRIGGER AS $$
DECLARE
    v_qty   NUMERIC(14,3);
    v_value NUMERIC(16,4);
BEGIN
    SELECT COALESCE(wac_qty, 0), COALESCE(wac_value, 0)
      INTO v_qty, v_value
      FROM product_costs
     WHERE product_id = NEW.product_id
     ORDER BY created_at DESC, movement_id DESC
     LIMIT 1;

    IF NEW.direction = 'in' THEN
        v_qty   := v_qty + NEW.quantity;
        v_value := v_value + NEW.quantity * NEW.unit_cost;
    ELSE
        v_qty   := v_qty - NEW.quantity;
        v_value := v_value - NEW.quantity * NEW.unit_cost;
    END IF;

    INSERT INTO product_costs (product_id, movement_id, qty, unit_cost, wac_qty, wac_value)
    VALUES (
        NEW.product_id,
        NEW.id,
        NEW.quantity,
        COALESCE(NEW.unit_cost, 0),
        GREATEST(v_qty, 0),
        GREATEST(v_value, 0)
    );

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_wac_fill_issue_cost ON stock_movements;
CREATE TRIGGER trg_wac_fill_issue_cost
    BEFORE INSERT ON stock_movements
    FOR EACH ROW
    EXECUTE FUNCTION fn_wac_fill_issue_cost();

DROP TRIGGER IF EXISTS trg_wac_on_movement ON stock_movements;
CREATE TRIGGER trg_wac_on_movement
    AFTER INSERT ON stock_movements
    FOR EACH ROW
    EXECUTE FUNCTION fn_wac_on_movement();

-- ════════════════════════════════════════════════════════════════
-- 6. v_stock_valuation: текущая оценка запасов по WAC
-- ════════════════════════════════════════════════════════════════
CREATE OR REPLACE VIEW v_stock_valuation AS
SELECT
    pc.product_id,
    p.sku,
    p.name,
    pc.wac_qty                        AS qty_on_hand,
    pc.wac_value                      AS total_value,
    CASE WHEN pc.wac_qty > 0
         THEN ROUND(pc.wac_value / pc.wac_qty, 4)
         ELSE 0
    END                               AS wac_unit_cost
FROM product_costs pc
JOIN products p ON p.id = pc.product_id
JOIN LATERAL (
    -- последняя WAC-запись по продукту
    SELECT 1
) lat ON TRUE
WHERE pc.movement_id = (
    SELECT pc2.movement_id
      FROM product_costs pc2
     WHERE pc2.product_id = pc.product_id
     ORDER BY pc2.created_at DESC, pc2.movement_id DESC
     LIMIT 1
);

-- ════════════════════════════════════════════════════════════════
-- 7. ЗАМЕНЁННЫЙ v_fefo_expiry_triage:
--    JOIN product_costs (последний WAC по продукту) вместо
--    подзапроса "последнего прихода" в каждой строке.
-- ════════════════════════════════════════════════════════════════
CREATE OR REPLACE VIEW v_fefo_expiry_triage AS
SELECT
    sl.id                AS lot_id,
    sl.lot_number,
    sl.product_id,
    p.sku,
    p.name               AS product_name,
    sl.warehouse_id,
    sl.qty_available,
    sl.uom_id,
    sl.expiry_date,
    sl.status            AS lot_status,
    CURRENT_DATE         AS triage_date,
    (sl.expiry_date - CURRENT_DATE) AS days_to_expiry,
    CASE
        WHEN sl.expiry_date < CURRENT_DATE                 THEN 'expired'
        WHEN sl.expiry_date <= CURRENT_DATE + INTERVAL '7 days'  THEN 'critical'
        WHEN sl.expiry_date <= CURRENT_DATE + INTERVAL '30 days' THEN 'warning'
        ELSE 'ok'
    END                  AS triage_level,
    -- Оценка под риском: количество × WAC (последний по продукту)
    ROUND(sl.qty_available * COALESCE(wac.wac_unit_cost, 0), 2) AS value_at_risk
FROM stock_lots sl
JOIN products p ON p.id = sl.product_id
LEFT JOIN LATERAL (
    SELECT CASE WHEN pc.wac_qty > 0
                THEN pc.wac_value / pc.wac_qty
                ELSE 0 END AS wac_unit_cost
      FROM product_costs pc
     WHERE pc.product_id = sl.product_id
     ORDER BY pc.created_at DESC, pc.movement_id DESC
     LIMIT 1
) wac ON TRUE
WHERE sl.qty_available > 0
  AND sl.expiry_date IS NOT NULL;

-- ════════════════════════════════════════════════════════════════
-- 8. MRP ↔ PO: очистка мусора + FK
-- ════════════════════════════════════════════════════════════════

-- До Шага 12 approve создавал receipt-документы и писал их ID
-- в mrp_recommendations.purchase_order_id — чистим.
UPDATE mrp_recommendations
   SET purchase_order_id = NULL
 WHERE purchase_order_id IS NOT NULL
   AND NOT EXISTS (
       SELECT 1 FROM purchase_orders po WHERE po.id = mrp_recommendations.purchase_order_id
   );

ALTER TABLE mrp_recommendations
    ADD CONSTRAINT fk_rec_po
    FOREIGN KEY (purchase_order_id) REFERENCES purchase_orders(id);

-- ════════════════════════════════════════════════════════════════
-- 9. Permissions: procurement.*
-- ════════════════════════════════════════════════════════════════

INSERT INTO permissions (code, description) VALUES
    ('procurement.read',    'Просмотр заказов поставщику'),
    ('procurement.write',   'Создание/редактирование заказов поставщику'),
    ('procurement.receive', 'Приёмка по заказам поставщику'),
    ('procurement.approve', 'Отправка/закрытие заказов поставщику')
ON CONFLICT (code) DO NOTHING;

-- admin, purchaser: все четыре; storekeeper: только receive
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.code IN ('admin', 'purchaser')
  AND p.code IN ('procurement.read', 'procurement.write',
                 'procurement.receive', 'procurement.approve')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
JOIN permissions p ON p.code = 'procurement.receive'
WHERE r.code = 'storekeeper'
ON CONFLICT DO NOTHING;

COMMIT;