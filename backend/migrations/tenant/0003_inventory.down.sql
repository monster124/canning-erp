DROP TRIGGER IF EXISTS trg_movement_update_lot     ON stock_movements;
DROP TRIGGER IF EXISTS trg_movement_update_balance ON stock_movements;
DROP FUNCTION IF EXISTS fn_update_lot_on_movement();
DROP FUNCTION IF EXISTS fn_update_balance_on_movement();
DROP FUNCTION IF EXISTS fn_expire_lots();

DROP TRIGGER IF EXISTS trg_count_lines_updated     ON count_lines;
DROP TRIGGER IF EXISTS trg_count_sheets_updated    ON count_sheets;
DROP TRIGGER IF EXISTS trg_transfer_lines_updated  ON transfer_lines;
DROP TRIGGER IF EXISTS trg_transfer_docs_updated   ON transfer_documents;
DROP TRIGGER IF EXISTS trg_issue_lines_updated     ON issue_lines;
DROP TRIGGER IF EXISTS trg_issue_docs_updated      ON issue_documents;
DROP TRIGGER IF EXISTS trg_receipt_lines_updated   ON receipt_lines;
DROP TRIGGER IF EXISTS trg_receipt_docs_updated    ON receipt_documents;
DROP TRIGGER IF EXISTS trg_stock_balances_updated  ON stock_balances;
DROP TRIGGER IF EXISTS trg_stock_lots_updated      ON stock_lots;

DROP TABLE IF EXISTS count_lines;
DROP TABLE IF EXISTS count_sheets;
DROP TABLE IF EXISTS transfer_lines;
DROP TABLE IF EXISTS transfer_documents;
DROP TABLE IF EXISTS issue_lines;
DROP TABLE IF EXISTS issue_documents;
DROP TABLE IF EXISTS receipt_lines;
DROP TABLE IF EXISTS receipt_documents;
DROP TABLE IF EXISTS stock_balances;
DROP TABLE IF EXISTS stock_movements;
DROP TABLE IF EXISTS stock_lots;

DROP TYPE IF EXISTS doc_status;
DROP TYPE IF EXISTS lot_status;
DROP TYPE IF EXISTS movement_type;