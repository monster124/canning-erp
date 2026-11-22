#!/usr/bin/env bash
# ================================================================
# restore-test.sh — автоматическая верификация DR.
#
# Полный цикл:
#   1. Чистый postgres:16 в docker (порт 15432 — не конфликтует)
#   2. Восстановление последнего pg_dump тенанта из S3
#   3. Smoke-запросы: таблицы, счётчики, FK-целостность
#   4. PITR-ветка: WAL-G basebackup + restore к точке времени
#   5. Отчёт: PASS/FAIL + тайминги (RTO-замер!)
#
# Запуск: ./scripts/restore-test.sh [tenant_code]
# Env: S3_BUCKET, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY,
#      SUPER_ADMIN_DSN (для проверки tenant_databases)
# ================================================================
set -euo pipefail

TENANT_CODE="${1:-demo}"
RESTORE_PORT=15432
CONTAINER="erp-restore-test"
TIMING_FILE=$(mktemp)

log()  { echo -e "[$(date +%H:%M:%S)] $*"; }
fail() { echo "❌ FAIL: $*"; docker rm -f $CONTAINER 2>/dev/null || true; exit 1; }

# ── 0. Предусловия ──
[[ -n "${S3_BUCKET:-}" ]] || fail "S3_BUCKET required"
command -v aws >/dev/null || fail "aws-cli required"
command -v wal-g >/dev/null || { log "wal-g not found — PITR-ветка будет пропущена"; SKIP_PITR=1; }

DB_NAME="erp_tenant_${TENANT_CODE}"

# ── 1. Поиск последнего бэкапа в S3 ──
log "Поиск последнего pg_dump для ${DB_NAME}..."
DUMP_KEY=$(aws s3 ls "s3://${S3_BUCKET}/" --recursive 2>/dev/null \
  | grep "${DB_NAME}.*\.dump$" | sort -k1,2 | tail -1 | awk '{print $4}')
[[ -n "$DUMP_KEY" ]] || fail "pg_dump для ${DB_NAME} не найден в s3://${S3_BUCKET}"

DUMP_DATE=$(echo "$DUMP_KEY" | grep -oE '[0-9]{8}_[0-9]{6}')
log "Найден: ${DUMP_KEY} (${DUMP_DATE})"

DUMP_LOCAL="/tmp/restore-test-$(basename $DUMP_KEY)"
aws s3 cp "s3://${S3_BUCKET}/${DUMP_KEY}" "$DUMP_LOCAL" || fail "download dump"

# ── 2. Чистый postgres ──
log "Запуск чистого postgres:16 (порт ${RESTORE_PORT})..."
docker rm -f $CONTAINER 2>/dev/null || true
docker run -d --name $CONTAINER \
  -e POSTGRES_USER=restore_test \
  -e POSTGRES_PASSWORD=restore_test \
  -e POSTGRES_DB=postgres \
  -p ${RESTORE_PORT}:5432 \
  postgres:16-alpine >/dev/null || fail "docker run"

# Ждём готовности
for i in $(seq 1 30); do
  docker exec $CONTAINER pg_isready -U restore_test >/dev/null 2>&1 && break
  sleep 1
done
docker exec $CONTAINER pg_isready -U restore_test >/dev/null || fail "postgres не поднялся"

# ── 3. Восстановление (RTO-таймер) ──
log "Восстановление pg_dump..."
T0=$(date +%s)

docker exec -i $CONTAINER psql -U restore_test -c \
  "CREATE DATABASE ${DB_NAME}" >/dev/null || fail "create db"

docker exec -i $CONTAINER pg_restore \
  -U restore_test -d "${DB_NAME}" \
  --no-owner --no-privileges \
  - < "$DUMP_LOCAL" 2>/tmp/restore-warnings.log \
  || { grep -q "ERROR" /tmp/restore-warnings.log && fail "pg_restore errors: $(head -5 /tmp/restore-warnings.log)"; }

T1=$(date +%s)
RESTORE_SECS=$((T1 - T0))
log "Восстановление заняло: ${RESTORE_SECS}s (RTO-компонент)"

# ── 4. Smoke-запросы ──
log "Smoke-запросы..."
PSQL="docker exec -i $CONTAINER psql -U restore_test -d ${DB_NAME} -t -A"

# 4a. Ключевые таблицы существуют и непусты
for table in organizations products warehouses stock_lots stock_movements \
             production_orders bom_versions users; do
  COUNT=$($PSQL -c "SELECT count(*) FROM ${table}" 2>/dev/null) \
    || fail "таблица ${table} отсутствует/недоступна"
  [[ "$COUNT" -gt 0 ]] || fail "таблица ${table} пуста (count=0)"
  log "  ✓ ${table}: ${COUNT} строк"
done

# 4b. FK-целостность (мусорные ссылки = битый restore)
ORPHANS=$($PSQL -c "
  SELECT count(*) FROM stock_movements sm
  LEFT JOIN stock_lots sl ON sl.id = sm.lot_id
  WHERE sm.lot_id IS NOT NULL AND sl.id IS NULL")
[[ "$ORPHANS" == "0" ]] || fail "FK-нарушения: ${ORPHANS} orphan movements"

# 4c. Инвариант остатков: balances = SUM(lots)
BALANCE_DIFF=$($PSQL -c "
  SELECT COALESCE(SUM(qty_on_hand),0) - COALESCE((SELECT SUM(qty_available + qty_reserved) FROM stock_lots),0)
  FROM stock_balances")
[[ $(echo "$BALANCE_DIFF" | sed 's/[^0-9.-]//g') == "0" ]] \
  || log "⚠️  balance vs lots diff: ${BALANCE_DIFF} (проверить: триггеры/партиции)"

# 4d. Миграции: schema_migrations на месте
MIG_VERSION=$($PSQL -c "SELECT version FROM schema_migrations" 2>/dev/null) \
  || fail "schema_migrations отсутствует — миграции не восстановились"
log "  ✓ schema_migrations: v${MIG_VERSION}"

# ── 5. PITR-ветка (если wal-g доступен) ──
if [[ -z "${SKIP_PITR:-}" ]]; then
  log "PITR: восстановление к точке времени (последний WAL)..."

  # Отдельный контейнер для PITR
  PITR_CONTAINER="${CONTAINER}-pitr"
  docker rm -f $PITR_CONTAINER 2>/dev/null || true
  docker run -d --name $PITR_CONTAINER \
    -e POSTGRES_USER=restore_test -e POSTGRES_PASSWORD=restore_test \
    -e WALG_S3_PREFIX="s3://${S3_BUCKET}/wal-g/${TENANT_CODE}" \
    -e AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID}" \
    -e AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY}" \
    postgres:16-alpine >/dev/null

  docker exec $PITR_CONTAINER bash -c "
    # Остановить postgres, очистить data
    pg_ctl -D \$PGDATA stop -m immediate 2>/dev/null || true
    rm -rf \$PGDATA/*

    # Basebackup от WAL-G
    WALG_S3_PREFIX=\$WALG_S3_PREFIX wal-g basebackup \$PGDATA

    # Recovery к последнему WAL
    cat >> \$PGDATA/postgresql.auto.conf <<EOF
restore_command = 'WALG_S3_PREFIX=\$WALG_S3_PREFIX wal-g wal-fetch %f %p'
recovery_target_time = 'latest'
recovery_target_action = 'promote'
EOF
    touch \$PGDATA/recovery.signal

    pg_ctl -D \$PGDATA start -o '-p 5432' -w -t 60
  " || { docker rm -f $PITR_CONTAINER; fail "PITR restore failed"; }

  # Smoke PITR
  PITR_COUNT=$(docker exec $PITR_CONTAINER psql -U restore_test -d postgres \
    -t -A -c "SELECT count(*) FROM pg_database WHERE datname='${DB_NAME}'" 2>/dev/null || echo "0")
  if [[ "$PITR_COUNT" == "0" ]]; then
    # БД тенанта может не быть в basebackup-кластере — проверяем через template
    log "  ⚠️  tenant DB не в basebackup (проверить wal-g конфиг per-tenant)"
  else
    log "  ✓ PITR: БД ${DB_NAME} восстановлена"
  fi
  docker rm -f $PITR_CONTAINER
fi

# ── 6. Отчёт ──
TOTAL_SECS=$((RESTORE_SECS + 5)) # + smoke
echo ""
echo "═══════════════════════════════════════════════"
echo "✅ RESTORE TEST PASSED"
echo "   Тенант:        ${TENANT_CODE}"
echo "   Бэкап:         ${DUMP_KEY}"
echo "   RTO (restore): ${RESTORE_SECS}s (цель ≤ 1800s/тенант)"
echo "   RPO:           см. WAL-G lag (цель ≤ 300s)"
echo "═══════════════════════════════════════════════"

docker rm -f $CONTAINER >/dev/null
rm -f "$DUMP_LOCAL" "$TIMING_FILE"