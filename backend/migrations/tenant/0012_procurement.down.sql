DROP VIEW IF EXISTS v_fefo_expiry_triage;      -- пересоздать старую версию с подзапросом
DROP VIEW IF EXISTS v_stock_valuation;
DROP TRIGGER trg_wac_on_movement ON stock_movements; DROP FUNCTION fn_wac_on_movement();
DROP TRIGGER trg_wac_fill_issue_cost ON stock_movements; DROP FUNCTION fn_wac_fill_issue_cost();
DROP TABLE product_costs;
DROP TRIGGER trg_po_rollback_on_receipt_cancel ON receipt_documents;
DROP FUNCTION fn_po_rollback_on_receipt_cancel();
ALTER TABLE receipt_lines DROP COLUMN po_line_id;
ALTER TABLE receipt_documents DROP COLUMN purchase_order_id;
ALTER TABLE mrp_recommendations DROP CONSTRAINT fk_rec_po;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'procurement.%');
DELETE FROM permissions WHERE code LIKE 'procurement.%';
DROP TABLE purchase_order_lines;
DROP TABLE purchase_orders;
DROP TYPE po_status;