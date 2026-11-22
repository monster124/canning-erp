-- Seed-down = полная очистка данных тенанта (demo-only цепочка).
-- Порядок обратный FK-зависимостям.
TRUNCATE production_order_reservations, material_consumptions, quality_checks,
         production_operations, production_batches, production_order_events,
         production_orders, mrp_incoming_supplies, mrp_recommendations,
         mrp_requirements, mrp_runs, mrp_product_params,
         count_lines, count_sheets, transfer_lines, transfer_documents,
         issue_lines, issue_documents, receipt_lines, receipt_documents,
         stock_movements, stock_lots, stock_balances, product_costs,
         maintenance_log, idempotency_keys,
         bom_lines, bom_versions, bom_headers,
         supplier_products, user_roles, users,
         customers, suppliers, products, storage_locations, warehouses,
         organizations
CASCADE;