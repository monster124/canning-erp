-- ============================================================
-- Super Admin DB: auth-инфраструктура для superadmin-пользователей
-- ============================================================

-- Блокировка brute-force (паритет с users тенанта)
ALTER TABLE super_admin_users
    ADD COLUMN failed_login_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN locked_until       TIMESTAMPTZ,
    ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT false;

-- ============================================================
-- Refresh-токены superadmin (ротация + replay-detection)
-- Отдельная таблица: refresh_tokens тенанта физически в другой БД
-- ============================================================
CREATE TABLE super_admin_refresh_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    super_admin_id  UUID NOT NULL REFERENCES super_admin_users(id) ON DELETE CASCADE,
    token_hash      TEXT        NOT NULL UNIQUE,   -- SHA-256(raw token); raw — CSPRNG 256 бит
    device_info     VARCHAR(255),
    ip_address      INET,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    replaced_by     UUID,                           -- Ссылка на новый токен при ротации
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_sa_refresh_expiry CHECK (expires_at > created_at)
);

CREATE INDEX idx_sa_refresh_hash ON super_admin_refresh_tokens(token_hash) WHERE revoked_at IS NULL;
CREATE INDEX idx_sa_refresh_admin ON super_admin_refresh_tokens(super_admin_id, expires_at);

-- ============================================================
-- Аудит auth-событий superadmin
-- ============================================================
CREATE TABLE super_admin_auth_audit_log (
    id              BIGSERIAL PRIMARY KEY,
    super_admin_id  UUID REFERENCES super_admin_users(id) ON DELETE SET NULL,
    email_attempted VARCHAR(255),
    event_type      VARCHAR(50) NOT NULL,   -- login_success, login_failed, login_locked,
                                            -- token_refreshed, token_replay_detected, logout
    ip_address      INET,
    user_agent      VARCHAR(512),
    details         JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sa_auth_audit_admin   ON super_admin_auth_audit_log(super_admin_id, created_at DESC);
CREATE INDEX idx_sa_auth_audit_event   ON super_admin_auth_audit_log(event_type, created_at DESC);