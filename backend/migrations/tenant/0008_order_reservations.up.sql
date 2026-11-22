-- ============================================================
-- БД Тенанта: учёт резервов сырья по производственным заказам.
--
-- Проблема: PlanOrder (Prompt 7) увеличивал stock_lots.qty_reserved,
-- но не сохранял маппинг заказ → партия → qty. CancelOrder не мог
-- корректно снять резервы. Эта таблица — источник истины для снятия.
--
-- Существующие резервы (до миграции) переносятся из material_consumptions
-- НЕ переносятся: они уже списаны (consumption = резерв использован).
-- Исторические qty_reserved без маппинга очищаем — данные
-- списания сохранены в material_consumptions и stock_movements.
-- ============================================================

CREATE TABLE production_order_reservations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    UUID NOT NULL REFERENCES production_orders(id) ON DELETE CASCADE,
    lot_id      UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    product_id  UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity    NUMERIC(18,3) NOT NULL,

    -- Снятие резерва: released_at NULL = активный резерв
    released_at TIMESTAMPTZ,
    released_by VARCHAR(255),

    -- Аудит
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by  VARCHAR(255) NOT NULL,

    CONSTRAINT chk_reservation_qty CHECK (quantity > 0)
);

CREATE INDEX idx_po_reservations_order   ON production_order_reservations(order_id) WHERE released_at IS NULL;
CREATE INDEX idx_po_reservations_lot     ON production_order_reservations(lot_id) WHERE released_at IS NULL;

-- ============================================================
-- Очистка "осиротевших" резервов без маппинга.
-- Безопасно: списокания учтены в material_consumptions.
-- ============================================================
UPDATE stock_lots
SET qty_reserved = 0,
    updated_at = now(),
    updated_by = 'migration_0008'
WHERE qty_reserved > 0
  AND NOT EXISTS (
      SELECT 1 FROM production_order_reservations r
      WHERE r.lot_id = stock_lots.id AND r.released_at IS NULL
  );