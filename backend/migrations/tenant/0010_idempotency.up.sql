-- ============================================================
-- БД Тенанта: идемпотентность мутаций
--
-- Модель (Stripe-семантика):
--   1. INSERT ... ON CONFLICT DO NOTHING → владелец ключа
--   2. Владелец выполняет хендлер → UPDATE статуса/ответа
--   3. Повтор с тем же ключом → закэшированный ответ
--   4. 5xx → DELETE (release) → клиент может ретраить
--   5. 'processing' старше stale_after → takeover (владелец умер)
--
-- Composite PK (key, tenant_id): tenant_id формально избыточен
-- (Database-per-tenant), но сохранён как defense-in-depth
-- и требование контракта.
-- ============================================================

CREATE TABLE idempotency_keys (
    key             UUID         NOT NULL,
    tenant_id       UUID         NOT NULL,
    endpoint        VARCHAR(255) NOT NULL,          -- "POST /api/inventory/receipts"
    request_hash    CHAR(64)     NOT NULL,          -- hex(SHA-256(method+path+body))
    status          VARCHAR(20)  NOT NULL DEFAULT 'processing',
    response_status INTEGER,
    response_body   TEXT,                            -- NULL: тело > 64KB или 5xx-release
    created_by      VARCHAR(255),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    completed_at    TIMESTAMPTZ,

    PRIMARY KEY (key, tenant_id),
    CONSTRAINT chk_idem_status CHECK (status IN ('processing', 'completed'))
);

-- Очистка: ленивый вероятностный sweep в store + pg_cron (Шаг 13)
CREATE INDEX idx_idem_created ON idempotency_keys(created_at);