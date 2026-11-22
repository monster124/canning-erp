DROP TRIGGER IF EXISTS trg_report_defs_updated ON report_definitions;
DROP TABLE IF EXISTS report_definitions;
DROP FUNCTION IF EXISTS fn_refresh_production_stats();
DROP MATERIALIZED VIEW IF EXISTS mv_daily_production_stats;
DROP VIEW IF EXISTS v_mrp_deficit;
DROP VIEW IF EXISTS v_production_summary;
DROP VIEW IF EXISTS v_fefo_expiry_triage;
DROP VIEW IF EXISTS v_stock_balances_report;