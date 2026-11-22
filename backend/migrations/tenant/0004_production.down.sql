DROP TRIGGER IF EXISTS trg_batch_calc_expiry ON production_batches;
DROP FUNCTION IF EXISTS fn_calc_batch_expiry();

DROP TRIGGER IF EXISTS trg_prod_ops_updated       ON production_operations;
DROP TRIGGER IF EXISTS trg_prod_batches_updated   ON production_batches;
DROP TRIGGER IF EXISTS trg_prod_orders_updated    ON production_orders;

DROP TABLE IF EXISTS production_order_events;
DROP TABLE IF EXISTS quality_checks;
DROP TABLE IF EXISTS material_consumptions;
DROP TABLE IF EXISTS production_operations;
DROP TABLE IF EXISTS production_batches;
DROP TABLE IF EXISTS operation_templates;
DROP TABLE IF EXISTS production_orders;

DROP TYPE IF EXISTS batch_status;
DROP TYPE IF EXISTS qc_result;
DROP TYPE IF EXISTS qc_check_type;
DROP TYPE IF EXISTS operation_type;
DROP TYPE IF EXISTS operation_status;
DROP TYPE IF EXISTS production_order_status;