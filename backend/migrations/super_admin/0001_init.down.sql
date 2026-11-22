-- Откат в обратном порядке (соблюдение FK-зависимостей)

DROP TRIGGER IF EXISTS trg_audit_customers  ON customers;
DROP TRIGGER IF EXISTS trg_audit_suppliers  ON suppliers;
DROP TRIGGER IF EXISTS trg_audit_products   ON products;

DROP TRIGGER IF EXISTS trg_customers_updated       ON customers;
DROP TRIGGER IF EXISTS trg_supplier_products_updated ON supplier_products;
DROP TRIGGER IF EXISTS trg_suppliers_updated       ON suppliers;
DROP TRIGGER IF EXISTS trg_products_updated        ON products;
DROP TRIGGER IF EXISTS trg_prod_cat_updated        ON product_categories;
DROP TRIGGER IF EXISTS trg_uom_units_updated       ON uom_units;
DROP TRIGGER IF EXISTS trg_uom_cat_updated         ON uom_categories;
DROP TRIGGER IF EXISTS trg_storage_loc_updated     ON storage_locations;
DROP TRIGGER IF EXISTS trg_warehouses_updated      ON warehouses;
DROP TRIGGER IF EXISTS trg_organizations_updated   ON organizations;

DROP FUNCTION IF EXISTS fn_audit_change();
DROP FUNCTION IF EXISTS fn_set_updated_at();

DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS supplier_products;
DROP TABLE IF EXISTS customers;
DROP TABLE IF EXISTS suppliers;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS product_categories;
DROP TABLE IF EXISTS uom_units;
DROP TABLE IF EXISTS uom_categories;
DROP TABLE IF EXISTS storage_locations;
DROP TABLE IF EXISTS warehouses;
DROP TABLE IF EXISTS organizations;

DROP TYPE IF EXISTS storage_temp_class;
DROP TYPE IF EXISTS location_type;
DROP TYPE IF EXISTS warehouse_type;
DROP TYPE IF EXISTS partner_type;
DROP TYPE IF EXISTS partner_status;
DROP TYPE IF EXISTS product_status;
DROP TYPE IF EXISTS product_type;