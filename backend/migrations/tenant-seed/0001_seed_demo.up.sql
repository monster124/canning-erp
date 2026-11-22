-- ============================================================
-- DEMO SEED — только для demo-тенантов (отдельная цепочка!)
--
-- Данные построены под демонстрацию ВСЕХ подсистем:
--   FEFO-триаж: expired / critical(+2д) / urgent(+6д) / warning(+60д)
--   MRP: намеренные дефициты (этикетки, банки 500мл, крышки 63мм,
--        перец, укроп, лук, морковь) → рекомендации к закупке
--   Производство: completed (история) + planned (с резервами) + in_progress
--   Трассируемость: LOT-TOM-EXP → PO-DEMO-0000 → LOT-FG-TOM-2401 → RetailX
--   WAC: приходы с ценами → product_costs заполняется триггерами
--
// ВАЖНО: партии вставляются с qty=0, количества заполняются
-- ТРИГГЕРАМИ от receipt-движений (балансы + WAC консистентны).
-- ============================================================

-- ── 0. Организация ──
INSERT INTO organizations (legal_name, short_name, tax_id, default_locale, timezone,
                           currency_code, phone, email, created_by, updated_by)
VALUES ('ООО «Демо-Консервный Завод»', 'ДемоКонсерв', '7700000001', 'ru', 'Europe/Moscow',
        'RUB', '+7-495-000-00-01', 'info@demo.erp', 'seed', 'seed');

-- ── 1. Склады + локации ──
INSERT INTO warehouses (id, code, name, warehouse_type, is_active, created_by, updated_by) VALUES
('e0000000-0000-4000-8000-000000000101', 'WH-RAW', 'Склад сырья',             'raw_materials',  true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000102', 'WH-FG',  'Склад готовой продукции', 'finished_goods', true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000103', 'WH-PKG', 'Склад упаковки',           'packaging',      true, 'seed', 'seed');

INSERT INTO storage_locations (id, warehouse_id, code, name, location_type, temp_class, is_active, created_by, updated_by) VALUES
('e0000000-0000-4000-8000-000000000111', 'e0000000-0000-4000-8000-000000000101', 'RAW-A',    'Стеллаж A',           'rack',  'ambient', true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000112', 'e0000000-0000-4000-8000-000000000101', 'RAW-B',    'Стеллаж B',           'rack',  'ambient', true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000113', 'e0000000-0000-4000-8000-000000000101', 'RAW-COLD', 'Холодильная камера',  'cold',  'cool',    true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000121', 'e0000000-0000-4000-8000-000000000102', 'FG-A',     'Стеллаж A',           'rack',  'ambient', true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000122', 'e0000000-0000-4000-8000-000000000102', 'FG-B',     'Стеллаж B',           'rack',  'ambient', true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000131', 'e0000000-0000-4000-8000-000000000103', 'PKG-A',    'Стеллаж A',           'rack',  'ambient', true, 'seed', 'seed'),
('e0000000-0000-4000-8000-000000000132', 'e0000000-0000-4000-8000-000000000103', 'PKG-B',    'Стеллаж B',           'rack',  'ambient', true, 'seed', 'seed');

-- ── 2. Продукты (30) ──
INSERT INTO products (id, sku, barcode, name, product_type, status,
                      base_uom_id, inventory_uom_id, procurement_uom_id,
                      shelf_life_days, storage_temp_class, net_weight_kg,
                      created_by, updated_by)
SELECT gen_random_uuid(), v.sku, v.barcode, v.name, v.ptype::product_type, 'active',
       u.id, u.id, pu.id,
       v.shelf, v.temp::storage_temp_class, v.net,
       'seed', 'seed'
FROM (VALUES
  -- Сырьё (овощи, зелень)
  ('RM-TOM-001', NULL::varchar, 'Томаты красные',                 'raw_material', 'kg',  NULL,      14,  'ambient', NULL::numeric),
  ('RM-CUC-001', NULL, 'Огурцы засолочные',               'raw_material', 'kg',  NULL,      10,  'cool',    NULL),
  ('RM-PAP-001', NULL, 'Перец болгарский',                'raw_material', 'kg',  NULL,      21,  'cool',    NULL),
  ('RM-ZUC-001', NULL, 'Кабачки',                         'raw_material', 'kg',  NULL,      20,  'ambient', NULL),
  ('RM-ONI-001', NULL, 'Лук репчатый',                    'raw_material', 'kg',  NULL,      60,  'ambient', NULL),
  ('RM-CAR-001', NULL, 'Морковь',                         'raw_material', 'kg',  NULL,      60,  'cool',    NULL),
  ('RM-GAR-001', NULL, 'Чеснок',                          'raw_material', 'kg',  NULL,      90,  'ambient', NULL),
  ('RM-PEA-001', NULL, 'Горошек зелёный свежий',          'raw_material', 'kg',  NULL,      180, 'frozen',  NULL),
  ('RM-DIL-001', NULL, 'Укроп свежий',                    'raw_material', 'kg',  NULL,      5,   'cool',    NULL),
  -- Вспомогательные (специи, растворы)
  ('RM-SALT-001', NULL, 'Соль пищевая',                   'consumable',   'kg',  NULL,      NULL, 'ambient', NULL),
  ('RM-SUG-001',  NULL, 'Сахар-песок',                    'consumable',   'kg',  NULL,      NULL, 'ambient', NULL),
  ('RM-VIN-001',  NULL, 'Уксус 9%',                       'consumable',   'l',   NULL,      365, 'ambient', NULL),
  ('RM-BAY-001',  NULL, 'Лавровый лист',                  'consumable',   'kg',  NULL,      730, 'ambient', NULL),
  ('RM-BPP-001',  NULL, 'Перец чёрный горошек',           'consumable',   'kg',  NULL,      730, 'ambient', NULL),
  ('RM-CIT-001',  NULL, 'Кислота лимонная',               'consumable',   'kg',  NULL,      730, 'ambient', NULL),
  -- Упаковка (procurement: box для банок/крышек)
  ('PK-JAR-320',  NULL, 'Банка жестяная 320 мл',          'packaging',    'pcs', 'box',     NULL, 'ambient', NULL),
  ('PK-JAR-500',  NULL, 'Банка стеклянная 500 мл',        'packaging',    'pcs', 'box',     NULL, 'ambient', NULL),
  ('PK-LID-82',   NULL, 'Крышка TWIST-OFF 82 мм',         'packaging',    'pcs', 'box',     NULL, 'ambient', NULL),
  ('PK-LID-63',   NULL, 'Крышка TWIST-OFF 63 мм',         'packaging',    'pcs', 'box',     NULL, 'ambient', NULL),
  ('PK-LBL-TOM',  NULL, 'Этикетка «Томаты в с/с»',        'packaging',    'pcs', NULL,      NULL, 'ambient', NULL),
  ('PK-LBL-CUC',  NULL, 'Этикетка «Огурцы маринованные»','packaging',    'pcs', NULL,      NULL, 'ambient', NULL),
  ('PK-LBL-ZUC',  NULL, 'Этикетка «Икра кабачковая»',     'packaging',    'pcs', NULL,      NULL, 'ambient', NULL),
  ('PK-BOX-12',   NULL, 'Короб картонный 12-баночный',    'packaging',    'pcs', NULL,      NULL, 'ambient', NULL),
  ('PK-PAL-EUR',  NULL, 'Паллета EUR',                    'packaging',    'pcs', NULL,      NULL, 'ambient', NULL),
  -- Полуфабрикаты
  ('SF-TOM-BLN',  NULL, 'Томаты бланшированные',          'semi_finished','kg',  NULL,      5,   'cool',    NULL),
  ('SF-MIX-VEG',  NULL, 'Смесь овощная маринадная',       'semi_finished','kg',  NULL,      5,   'cool',    NULL),
  -- Готовая продукция (barcode для сканера, net для веса)
  ('FG-TOM-320',  '4600000000017', 'Томаты в собственном соку 320 мл',  'finished_good', 'pcs', NULL, 730, 'ambient', 0.34),
  ('FG-CUC-500',  '4600000000024', 'Огурцы маринованные 500 мл',        'finished_good', 'pcs', NULL, 540, 'ambient', 0.52),
  ('FG-ZUC-320',  '4600000000031', 'Икра кабачковая 320 мл',            'finished_good', 'pcs', NULL, 365, 'ambient', 0.33),
  ('FG-PEA-320',  '4600000000048', 'Горошек зелёный консервированный 320 мл', 'finished_good', 'pcs', NULL, 730, 'ambient', 0.35)
) AS v(sku, barcode, name, ptype, uom, puom, shelf, temp, net)
JOIN uom_units u  ON u.code = v.uom
LEFT JOIN uom_units pu ON pu.code = v.puom;

-- ── 3. Поставщики (5) ──
INSERT INTO suppliers (id, code, name, status, contact_person, contact_email, phone,
                       lead_time_days, min_order_qty, payment_terms, created_by, updated_by)
SELECT gen_random_uuid(), v.code, v.name, 'active', v.person, v.email, v.phone,
       v.lead, v.moq, '30 days net', 'seed', 'seed'
FROM (VALUES
  ('SUP-AGRO', 'AgroTrade Ltd',  'Иван Петров',  'sales@agrotrade.example',  '+7-900-111-22-33', 7,  100),
  ('SUP-SALT', 'SaltCom',        'Ольга Сидорова','orders@saltcom.example',  '+7-900-222-33-44', 14, 25),
  ('SUP-PACK', 'PackCo',         'Сергей Козлов', 'sales@packco.example',    '+7-900-333-44-55', 21, 500),
  ('SUP-PRINT','LabelPrint',     'Анна Волкова',  'hello@labelprint.example','+7-900-444-55-66', 10, 1000),
  ('SUP-CHEM', 'VinegarPlus',    'Павел Морозов', 'sales@vinegarplus.example','+7-900-555-66-77', 5,  50)
) AS v(code, name, person, email, phone, lead, moq);

-- Цены (за ед. закупки; MOQ/кратность — для MRP-рекомендаций)
INSERT INTO supplier_products (id, supplier_id, product_id, unit_price, price_currency,
                               min_order_qty, order_multiple, is_preferred, created_by, updated_by)
SELECT gen_random_uuid(), s.id, p.id, v.price, 'RUB', v.moq, v.mult, true, 'seed', 'seed'
FROM (VALUES
  ('SUP-AGRO', 'RM-TOM-001', 45.00, 200, 50),
  ('SUP-AGRO', 'RM-CUC-001', 55.00, 100, 50),
  ('SUP-AGRO', 'RM-PAP-001', 70.00, 50,  25),
  ('SUP-AGRO', 'RM-ZUC-001', 35.00, 100, 50),
  ('SUP-AGRO', 'RM-ONI-001', 25.00, 100, 50),
  ('SUP-AGRO', 'RM-CAR-001', 30.00, 100, 50),
  ('SUP-AGRO', 'RM-GAR-001', 120.00, 25, 5),
  ('SUP-AGRO', 'RM-DIL-001', 90.00, 10,  5),
  ('SUP-SALT', 'RM-SALT-001', 12.00, 25, 25),
  ('SUP-SALT', 'RM-SUG-001',  45.00, 50, 25),
  ('SUP-SALT', 'RM-BAY-001',  350.00, 5,  1),
  ('SUP-SALT', 'RM-BPP-001',  400.00, 5,  1),
  ('SUP-CHEM', 'RM-VIN-001',  60.00, 200, 50),
  ('SUP-CHEM', 'RM-CIT-001',  95.00, 25,  5),
  ('SUP-PACK', 'PK-JAR-320',  102.00, 500, 100),   -- за box (12 шт)
  ('SUP-PACK', 'PK-JAR-500',  130.00, 300, 100),
  ('SUP-PACK', 'PK-LID-82',   48.00,  500, 100),
  ('SUP-PACK', 'PK-LID-63',   42.00,  500, 100),
  ('SUP-PACK', 'PK-BOX-12',   15.00,  200, 50),
  ('SUP-PACK', 'PK-PAL-EUR',  250.00, 10,  10),
  ('SUP-PRINT','PK-LBL-TOM',  0.85,   5000, 1000),
  ('SUP-PRINT','PK-LBL-CUC',  0.85,   5000, 1000),
  ('SUP-PRINT','PK-LBL-ZUC',  0.90,   5000, 1000)
) AS v(sup, sku, price, moq, mult)
JOIN suppliers s ON s.code = v.sup
JOIN products p  ON p.sku  = v.sku;

-- ── 4. Клиент (для demo трассируемости/отгрузок) ──
INSERT INTO customers (id, code, name, status, contact_email, created_by, updated_by)
VALUES (gen_random_uuid(), 'CUS-RETAILX', 'RetailX Ltd', 'active', 'orders@retailx.example', 'seed', 'seed');

-- ── 5. BOM (4: 3 ГП + 1 полуфабрикат → многоуровневый MRP) ──
INSERT INTO bom_headers (id, product_id, created_by, updated_by)
SELECT gen_random_uuid(), p.id, 'seed', 'seed'
FROM products p
WHERE p.sku IN ('FG-TOM-320', 'FG-CUC-500', 'FG-ZUC-320', 'SF-MIX-VEG');

INSERT INTO bom_versions (id, header_id, version_no, status, valid_from, approved_at,
                          approved_by, notes, created_by, updated_by)
SELECT gen_random_uuid(), bh.id, 1, 'approved',
       now() - interval '30 days', now() - interval '30 days', 'seed',
       'Demo BOM v1', 'seed', 'seed'
FROM bom_headers bh
JOIN products p ON p.id = bh.product_id
WHERE p.sku IN ('FG-TOM-320', 'FG-CUC-500', 'FG-ZUC-320', 'SF-MIX-VEG');

INSERT INTO bom_lines (id, version_id, component_product_id, quantity, uom_id,
                       scrap_factor, operation_type, created_by, updated_by)
SELECT gen_random_uuid(), bv.id, p.id, v.qty, u.id, v.scrap, v.op::operation_type, 'seed', 'seed'
FROM (VALUES
  -- FG-TOM-320: томаты + соль + упаковка
  ('FG-TOM-320', 'RM-TOM-001', 0.350, 'kg',  1.05, 'preparation'),
  ('FG-TOM-320', 'RM-SALT-001',0.005, 'kg',  1.00, 'preparation'),
  ('FG-TOM-320', 'RM-CIT-001', 0.001, 'kg',  1.00, 'preparation'),
  ('FG-TOM-320', 'PK-JAR-320', 1.020, 'pcs', 1.00, 'filling'),
  ('FG-TOM-320', 'PK-LID-82',  1.010, 'pcs', 1.00, 'sealing'),
  ('FG-TOM-320', 'PK-LBL-TOM', 1.000, 'pcs', 1.00, 'labeling'),
  ('FG-TOM-320', 'PK-BOX-12',  0.085, 'pcs', 1.00, 'packaging'),
  -- FG-CUC-500: ПОЛУФАБРИКАТ (многоуровневость!) + маринад + упаковка
  ('FG-CUC-500', 'SF-MIX-VEG', 0.400, 'kg',  1.03, 'preparation'),
  ('FG-CUC-500', 'RM-VIN-001', 0.020, 'l',   1.00, 'preparation'),
  ('FG-CUC-500', 'RM-SALT-001',0.010, 'kg',  1.00, 'preparation'),
  ('FG-CUC-500', 'RM-SUG-001', 0.008, 'kg',  1.00, 'preparation'),
  ('FG-CUC-500', 'PK-JAR-500', 1.020, 'pcs', 1.00, 'filling'),
  ('FG-CUC-500', 'PK-LID-63',  1.010, 'pcs', 1.00, 'sealing'),
  ('FG-CUC-500', 'PK-LBL-CUC', 1.000, 'pcs', 1.00, 'labeling'),
  ('FG-CUC-500', 'PK-BOX-12',  0.085, 'pcs', 1.00, 'packaging'),
  -- FG-ZUC-320
  ('FG-ZUC-320', 'RM-ZUC-001', 0.400, 'kg',  1.08, 'preparation'),
  ('FG-ZUC-320', 'RM-ONI-001', 0.030, 'kg',  1.00, 'preparation'),
  ('FG-ZUC-320', 'RM-CAR-001', 0.020, 'kg',  1.00, 'preparation'),
  ('FG-ZUC-320', 'RM-SALT-001',0.008, 'kg',  1.00, 'preparation'),
  ('FG-ZUC-320', 'RM-BPP-001', 0.0005,'kg',  1.00, 'preparation'),
  ('FG-ZUC-320', 'PK-JAR-320', 1.020, 'pcs', 1.00, 'filling'),
  ('FG-ZUC-320', 'PK-LID-82',  1.010, 'pcs', 1.00, 'sealing'),
  ('FG-ZUC-320', 'PK-LBL-ZUC', 1.000, 'pcs', 1.00, 'labeling'),
  ('FG-ZUC-320', 'PK-BOX-12',  0.085, 'pcs', 1.00, 'packaging'),
  -- SF-MIX-VEG (уровень 2)
  ('SF-MIX-VEG', 'RM-CUC-001', 0.700, 'kg',  1.05, 'preparation'),
  ('SF-MIX-VEG', 'RM-PAP-001', 0.150, 'kg',  1.00, 'preparation'),
  ('SF-MIX-VEG', 'RM-GAR-001', 0.010, 'kg',  1.00, 'preparation'),
  ('SF-MIX-VEG', 'RM-DIL-001', 0.020, 'kg',  1.00, 'preparation')
) AS v(fg_sku, comp_sku, qty, uom, scrap, op)
JOIN products fg ON fg.sku = v.fg_sku
JOIN bom_headers bh ON bh.product_id = fg.id
JOIN bom_versions bv ON bv.header_id = bh.id AND bv.status = 'approved'
JOIN products p ON p.sku = v.comp_sku
JOIN uom_units u ON u.code = v.uom;

-- ── 6. Производственные заказы (3: completed / planned / in_progress) ──
INSERT INTO production_orders (id, order_number, order_date, planned_start_date, planned_end_date,
                               actual_start_date, actual_end_date, product_id, planned_qty,
                               actual_qty, scrap_qty, uom_id, bom_version_id, status, priority,
                               materials_consumed, created_by, updated_by)
SELECT gen_random_uuid(), v.po_number, CURRENT_DATE - v.created_days,
       CURRENT_DATE - v.created_days + v.pstart, CURRENT_DATE - v.created_days + v.pend,
       CASE WHEN v.astart IS NULL THEN NULL ELSE CURRENT_DATE - v.astart END,
       CASE WHEN v.aend   IS NULL THEN NULL ELSE CURRENT_DATE - v.aend   END,
       p.id, v.planned, v.actual, v.scrap, u.id, bv.id, v.status::production_order_status,
       v.priority, v.consumed, 'seed', 'seed'
FROM (VALUES
  ('PO-DEMO-0000', 30, 0, 2, 30, 28, 1000, 960,  40, 'completed',   5, true),
  ('PO-DEMO-0001', 2,  3, 10, NULL, NULL, 1000, 0,   0,  'planned',     3, false),
  ('PO-DEMO-0002', 2,  1, 7,  2,    NULL, 500,  0,   0,  'in_progress', 2, false)
) AS v(po_number, created_days, pstart, pend, astart, aend, planned, actual, scrap, status, priority, consumed)
JOIN products p ON p.sku = v.po_product
JOIN uom_units u ON u.code = 'pcs'
JOIN bom_headers bh ON bh.product_id = p.id
JOIN bom_versions bv ON bv.header_id = bh.id AND bv.status = 'approved'
CROSS JOIN (VALUES
  ('PO-DEMO-0000', 'FG-TOM-320'),
  ('PO-DEMO-0001', 'FG-TOM-320'),
  ('PO-DEMO-0002', 'FG-CUC-500')
) AS m(po_number, po_product)
WHERE v.po_number = m.po_number;

-- ── 7. Партии (15; qty=0 — заполнят триггеры от движений) ──
-- Сырьё + упаковка
INSERT INTO stock_lots (id, lot_number, product_id, warehouse_id, location_id, uom_id,
                        qty_received, qty_available, qty_reserved, production_date, expiry_date,
                        supplier_id, supplier_lot, status, created_by, updated_by)
SELECT gen_random_uuid(), v.lot, p.id, w.id, l.id, u.id, 0, 0, 0,
       CURRENT_DATE - v.age,
       CASE WHEN v.exp IS NULL THEN NULL ELSE CURRENT_DATE + v.exp END,
       s.id, v.sup_lot, v.status::lot_status, 'seed', 'seed'
FROM (VALUES
  ('LOT-TOM-EXP',    'RM-TOM-001',  'WH-RAW', 'RAW-A',    'kg',  40, -5,   'SUP-AGRO', 'AG-2024-077', 'expired'),
  ('LOT-TOM-CRIT',   'RM-TOM-001',  'WH-RAW', 'RAW-A',    'kg',  3,  2,    'SUP-AGRO', 'AG-2024-081', 'active'),
  ('LOT-TOM-OK',     'RM-TOM-001',  'WH-RAW', 'RAW-B',    'kg',  10, 20,   'SUP-AGRO', 'AG-2024-069', 'active'),
  ('LOT-CUC-URG',    'RM-CUC-001',  'WH-RAW', 'RAW-COLD', 'kg',  4,  6,    'SUP-AGRO', 'AG-2024-083', 'active'),
  ('LOT-CUC-OK',     'RM-CUC-001',  'WH-RAW', 'RAW-COLD', 'kg',  12, 25,   'SUP-AGRO', 'AG-2024-071', 'active'),
  ('LOT-SALT-01',    'RM-SALT-001', 'WH-RAW', 'RAW-A',    'kg',  90, NULL, 'SUP-SALT', 'SC-2024-012', 'active'),
  ('LOT-VIN-01',     'RM-VIN-001',  'WH-RAW', 'RAW-A',    'l',   60, 180,  'SUP-CHEM', 'VP-2024-005', 'active'),
  ('LOT-GAR-01',     'RM-GAR-001',  'WH-RAW', 'RAW-B',    'kg',  20, 8,    'SUP-AGRO', 'AG-2024-075', 'active'),
  ('LOT-JAR-320-A',  'PK-JAR-320',  'WH-PKG', 'PKG-A',    'pcs', 45, NULL, 'SUP-PACK', 'PC-2024-101', 'active'),
  ('LOT-JAR-320-B',  'PK-JAR-320',  'WH-PKG', 'PKG-B',    'pcs', 15, NULL, 'SUP-PACK', 'PC-2024-118', 'active'),
  ('LOT-LID-82-01',  'PK-LID-82',   'WH-PKG', 'PKG-A',    'pcs', 45, NULL, 'SUP-PACK', 'PC-2024-102', 'active'),
  ('LOT-BOX-01',     'PK-BOX-12',   'WH-PKG', 'PKG-B',    'pcs', 30, NULL, 'SUP-PACK', 'PC-2024-095', 'active')
) AS v(lot, sku, wh, loc, uom, age, exp, sup, sup_lot, status)
JOIN products p ON p.sku = v.sku
JOIN warehouses w ON w.code = v.wh
JOIN storage_locations l ON l.code = v.loc AND l.warehouse_id = w.id
JOIN uom_units u ON u.code = v.uom
JOIN suppliers s ON s.code = v.sup;

-- Готовая продукция (LOT-FG-TOM-2401 связана с completed-заказом → трассируемость)
INSERT INTO stock_lots (id, lot_number, product_id, warehouse_id, location_id, uom_id,
                        qty_received, qty_available, qty_reserved, production_date, expiry_date,
                        status, production_order_id, created_by, updated_by)
SELECT gen_random_uuid(), v.lot, p.id, w.id, l.id, u.id, 0, 0, 0,
       CURRENT_DATE - v.age,
       CASE WHEN v.exp IS NULL THEN NULL ELSE CURRENT_DATE + v.exp END,
       'active',
       CASE WHEN v.lot = 'LOT-FG-TOM-2401' THEN po.id ELSE NULL END,
       'seed', 'seed'
FROM (VALUES
  ('LOT-FG-TOM-2401',  'FG-TOM-320', 'WH-FG', 'FG-A', 'pcs', 30, 700),
  ('LOT-FG-TOM-2402',  'FG-TOM-320', 'WH-FG', 'FG-B', 'pcs', 5,  60),
  ('LOT-FG-CUC-2401',  'FG-CUC-500', 'WH-FG', 'FG-A', 'pcs', 20, 500)
) AS v(lot, sku, wh, loc, uom, age, exp)
JOIN products p ON p.sku = v.sku
JOIN warehouses w ON w.code = v.wh
JOIN storage_locations l ON l.code = v.loc AND l.warehouse_id = w.id
JOIN uom_units u ON u.code = v.uom
LEFT JOIN production_orders po ON po.order_number = 'PO-DEMO-0000';

-- ── 8. Движения (триггеры заполняют lots/balances/WAC) ──
-- 8a. Приходы сырья/упаковки (с ценами → WAC)
INSERT INTO stock_movements (movement_type, product_id, lot_id, to_warehouse_id, to_location_id,
                             quantity, uom_id, unit_cost, doc_type, doc_number, created_by)
SELECT 'receipt', sl.product_id, sl.id, sl.warehouse_id, sl.location_id,
       v.qty, sl.uom_id, v.cost, 'seed', 'SEED-' || v.lot, 'seed'
FROM (VALUES
  ('LOT-TOM-EXP',   350, 45.00),
  ('LOT-TOM-CRIT',  120, 46.50),
  ('LOT-TOM-OK',    400, 44.00),
  ('LOT-CUC-URG',   150, 56.00),
  ('LOT-CUC-OK',    300, 54.00),
  ('LOT-SALT-01',   200, 12.00),
  ('LOT-VIN-01',    500, 60.00),
  ('LOT-GAR-01',    25,  120.00),
  ('LOT-JAR-320-A', 5000, 8.50),
  ('LOT-JAR-320-B', 3000, 8.80),
  ('LOT-LID-82-01', 6000, 4.00),
  ('LOT-BOX-01',    400, 15.00)
) AS v(lot, qty, cost)
JOIN stock_lots sl ON sl.lot_number = v.lot;

-- 8b. Приход ГП (production_in; unit_cost → WAC)
INSERT INTO stock_movements (movement_type, product_id, lot_id, to_warehouse_id, to_location_id,
                             quantity, uom_id, unit_cost, doc_type, doc_id, doc_number, created_by)
SELECT 'production_in', sl.product_id, sl.id, sl.warehouse_id, sl.location_id,
       v.qty, sl.uom_id, v.cost, 'production', po.id, po.order_number, 'seed'
FROM (VALUES
  ('LOT-FG-TOM-2401', 960, 25.00),
  ('LOT-FG-TOM-2402', 480, 25.00),
  ('LOT-FG-CUC-2401', 600, 38.00)
) AS v(lot, qty, cost)
JOIN stock_lots sl ON sl.lot_number = v.lot
LEFT JOIN production_orders po ON po.id = sl.production_order_id;

-- 8c. Списание сырья в completed-заказ (unit_cost NULL → WAC-триггер)
INSERT INTO stock_movements (movement_type, product_id, lot_id, from_warehouse_id, from_location_id,
                             quantity, uom_id, doc_type, doc_id, doc_number, created_by)
SELECT 'issue', sl.product_id, sl.id, sl.warehouse_id, sl.location_id,
       v.qty, sl.uom_id, 'production', po.id, po.order_number, 'seed'
FROM (VALUES
  ('LOT-TOM-EXP',   300),
  ('LOT-SALT-01',   5),
  ('LOT-JAR-320-A', 980),
  ('LOT-LID-82-01', 970)
) AS v(lot, qty)
JOIN stock_lots sl ON sl.lot_number = v.lot
JOIN production_orders po ON po.order_number = 'PO-DEMO-0000';

-- 8d. Трассировка: заказ ↔ партии (backward/forward из PO-DEMO-0000)
INSERT INTO material_consumptions (id, order_id, product_id, lot_id, quantity, uom_id,
                                   consumption_type, created_by)
SELECT gen_random_uuid(), po.id, sl.product_id, sl.id, v.qty, sl.uom_id, 'standard', 'seed'
FROM (VALUES
  ('LOT-TOM-EXP',   300),
  ('LOT-SALT-01',   5),
  ('LOT-JAR-320-A', 980),
  ('LOT-LID-82-01', 970)
) AS v(lot, qty)
JOIN stock_lots sl ON sl.lot_number = v.lot
JOIN production_orders po ON po.order_number = 'PO-DEMO-0000';

-- ── 9. Отгрузка клиенту (forward-трассировка до RetailX) ──
INSERT INTO issue_documents (id, doc_number, doc_date, warehouse_id, status, issue_reason,
                             customer_id, created_by, updated_by)
SELECT gen_random_uuid(), 'ISS-DEMO-0001', CURRENT_DATE - 5, w.id, 'confirmed', 'sale',
       c.id, 'seed', 'seed'
FROM warehouses w JOIN customers c ON c.code = 'CUS-RETAILX'
WHERE w.code = 'WH-FG';

INSERT INTO issue_lines (id, issue_id, line_no, product_id, lot_id, quantity, uom_id, created_by, updated_by)
SELECT gen_random_uuid(), d.id, 1, sl.product_id, sl.id, 600, sl.uom_id, 'seed', 'seed'
FROM issue_documents d JOIN stock_lots sl ON sl.lot_number = 'LOT-FG-TOM-2401'
WHERE d.doc_number = 'ISS-DEMO-0001';

INSERT INTO stock_movements (movement_type, product_id, lot_id, from_warehouse_id, from_location_id,
                             quantity, uom_id, doc_type, doc_id, doc_number, created_by)
SELECT 'issue', sl.product_id, sl.id, sl.warehouse_id, sl.location_id,
       600, sl.uom_id, 'issue', d.id, d.doc_number, 'seed'
FROM stock_lots sl JOIN issue_documents d ON d.doc_number = 'ISS-DEMO-0001'
WHERE sl.lot_number = 'LOT-FG-TOM-2401';

-- ── 10. Партии запуска ──
INSERT INTO production_batches (id, order_id, batch_number, planned_qty, actual_qty, uom_id,
                                status, production_date, target_warehouse_id, created_by, updated_by)
SELECT gen_random_uuid(), po.id, 'PB-' || po.order_number, po.planned_qty, po.actual_qty, po.uom_id,
       CASE po.status::text
         WHEN 'completed'    THEN 'completed'
         WHEN 'in_progress' THEN 'in_progress'
         ELSE 'planned'
       END::batch_status,
       po.order_date, w.id, 'seed', 'seed'
FROM production_orders po
JOIN warehouses w ON w.code = 'WH-FG';

-- ── 11. Операции (из шаблонов 0004) ──
INSERT INTO production_operations (id, order_id, sequence_no, operation_type, name, description,
                                   planned_duration_min, parameters, status, created_by, updated_by)
SELECT gen_random_uuid(), po.id, ot.sequence_no, ot.operation_type, ot.name, ot.description,
       ot.planned_duration_min, ot.default_parameters, 'pending', 'seed', 'seed'
FROM production_orders po
JOIN products p ON p.id = po.product_id
JOIN operation_templates ot ON ot.product_type = p.product_type
ORDER BY po.order_number, ot.sequence_no;

-- PO-DEMO-0000: все завершены
UPDATE production_operations SET status = 'completed',
       actual_start_at = now() - interval '30 days',
       actual_end_at   = now() - interval '30 days' + (planned_duration_min * interval '1 minute'),
       input_qty = 1000, output_qty = 960, scrap_qty = 40
WHERE order_id = (SELECT id FROM production_orders WHERE order_number = 'PO-DEMO-0000');

-- PO-DEMO-0002: 3 завершены, 4-я (filling) выполняется
UPDATE production_operations SET status = 'completed',
       actual_start_at = now() - interval '2 days',
       actual_end_at   = now() - interval '2 days' + (planned_duration_min * interval '1 minute'),
       input_qty = 500, output_qty = 495
WHERE order_id = (SELECT id FROM production_orders WHERE order_number = 'PO-DEMO-0002')
  AND sequence_no <= 3;

UPDATE production_operations SET status = 'running',
       actual_start_at = now() - interval '3 hours',
       operator_name = 'Мария Иванова', input_qty = 495
WHERE order_id = (SELECT id FROM production_orders WHERE order_number = 'PO-DEMO-0002')
  AND sequence_no = 4;

-- ── 12. Резервы под PO-DEMO-0001 (planned) ──
UPDATE stock_lots SET qty_reserved = 367.5, updated_by = 'seed' WHERE lot_number = 'LOT-TOM-OK';
UPDATE stock_lots SET qty_reserved = 1020,  updated_by = 'seed' WHERE lot_number = 'LOT-JAR-320-A';
UPDATE stock_lots SET qty_reserved = 1010,  updated_by = 'seed' WHERE lot_number = 'LOT-LID-82-01';

INSERT INTO production_order_reservations (id, order_id, lot_id, product_id, quantity, created_by)
SELECT gen_random_uuid(), po.id, sl.id, sl.product_id, v.qty, 'seed'
FROM (VALUES
  ('LOT-TOM-OK',    367.5),
  ('LOT-JAR-320-A', 1020),
  ('LOT-LID-82-01', 1010)
) AS v(lot, qty)
JOIN stock_lots sl ON sl.lot_number = v.lot
JOIN production_orders po ON po.order_number = 'PO-DEMO-0001';

-- ── 13. Пользователи (пароли → cmd/seed-credentials, argon2id из env) ──
INSERT INTO users (id, email, password_hash, full_name, locale, status, created_by, updated_by)
VALUES
  (gen_random_uuid(), 'admin@demo.erp',        'PENDING-SEED-CREDENTIALS', 'Администратор Демо', 'ru', 'pending', 'seed', 'seed'),
  (gen_random_uuid(), 'technologist@demo.erp', 'PENDING-SEED-CREDENTIALS', 'Технолог Демо',      'ru', 'pending', 'seed', 'seed'),
  (gen_random_uuid(), 'storekeeper@demo.erp',  'PENDING-SEED-CREDENTIALS', 'Кладовщик Демо',     'ru', 'pending', 'seed', 'seed'),
  (gen_random_uuid(), 'purchaser@demo.erp',    'PENDING-SEED-CREDENTIALS', 'Закупщик Демо',      'ru', 'pending', 'seed', 'seed');

INSERT INTO user_roles (user_id, role_id, granted_by)
SELECT u.id, r.id, 'seed'
FROM (VALUES
  ('admin@demo.erp',        'admin'),
  ('technologist@demo.erp', 'technologist'),
  ('storekeeper@demo.erp',  'storekeeper'),
  ('purchaser@demo.erp',    'purchaser')
) AS v(email, role_code)
JOIN users u ON u.email = v.email
JOIN roles r ON r.code = v.role_code;

-- ── 14. MRP-параметры (safety stock / MOQ / поставщик) ──
INSERT INTO mrp_product_params (id, product_id, safety_stock_qty, moq, order_multiple,
                                default_supplier_id, lead_time_days, lot_sizing_strategy,
                                created_by, updated_by)
SELECT gen_random_uuid(), p.id, v.safety, v.moq, v.mult, s.id, v.lead, 'lot_for_lot', 'seed', 'seed'
FROM (VALUES
  ('RM-TOM-001', 50,   200, 50,  'SUP-AGRO', 7),
  ('RM-CUC-001', 40,   100, 50,  'SUP-AGRO', 7),
  ('PK-JAR-320', 1000, 500, 100, 'SUP-PACK', 21),
  ('PK-LID-82',  500,  200, 100, 'SUP-PACK', 21)
) AS v(sku, safety, moq, mult, sup, lead)
JOIN products p ON p.sku = v.sku
JOIN suppliers s ON s.code = v.sup;