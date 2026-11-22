DROP TABLE IF EXISTS super_admin_auth_audit_log;
DROP TABLE IF EXISTS super_admin_refresh_tokens;
ALTER TABLE super_admin_users
    DROP COLUMN IF EXISTS must_change_password,
    DROP COLUMN IF EXISTS locked_until,
    DROP COLUMN IF EXISTS failed_login_count;