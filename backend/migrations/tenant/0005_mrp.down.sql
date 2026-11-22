DROP TRIGGER IF EXISTS trg_mrp_supersede ON mrp_runs;
DROP FUNCTION IF EXISTS fn_supersede_prev_runs();

DROP TRIGGER IF EXISTS trg_mrp_params_updated ON mrp_product_params;
DROP TRIGGER IF EXISTS trg_mrp_rec_updated ON mrp_recommendations;

DROP TABLE IF EXISTS mrp_incoming_supplies;
DROP TABLE IF EXISTS mrp_product_params;
DROP TABLE IF EXISTS mrp_recommendations;
DROP TABLE IF EXISTS mrp_requirements;
DROP TABLE IF EXISTS mrp_runs;

DROP TYPE IF EXISTS recommendation_status;
DROP TYPE IF EXISTS demand_source;
DROP TYPE IF EXISTS requirement_type;
DROP TYPE IF EXISTS mrp_run_status;