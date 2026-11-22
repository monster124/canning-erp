-- ============================================================
-- БД Тенанта: журнал запусков обслуживания (K8s CronJob runner)
-- Даёт доказательство выполнения задач + отладку без K8s-логов
-- ============================================================

CREATE TABLE maintenance_log (
    id              BIGSERIAL PRIMARY KEY,
    job_name        VARCHAR(50)  NOT NULL,   -- expire_lots | refresh_stats | idempotency_sweep
    started_at      TIMESTAMPTZ  NOT NULL,
    duration_ms     BIGINT       NOT NULL,
    rows_affected   INTEGER,
    error           TEXT,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_maintenance_log_job ON maintenance_log(job_name, created_at DESC);