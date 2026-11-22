# DR Runbook — восстановление тенанта

## Цели
| Метрика | Цель | Обеспечение |
|---|---|---|
| **RPO** | ≤ 5 мин | WAL-G: непрерывная архивация WAL (sidecar, 30с интервал) |
| **RTO** | ≤ 30 мин/тенант | pg_dump daily + WAL-G PITR + этот runbook |

## Сценарий A: восстановление тенанта из pg_dump (новый кластер)

### Когда использовать
- Повреждение БД тенанта (логическая порча, DROP, ransomware)
- Миграция на новый кластер
- Полная потеря кластера (все тенанты — повторить A для каждого)

### Шаги

**1. Определить тенант и бэкап**
```bash
TENANT_CODE=demo
DB_NAME=erp_tenant_${TENANT_CODE}

# Последний бэкап (формат: YYYY/MM/DD/erp_tenant_X_YYYYMMDD_HHMMSS.dump)
aws s3 ls s3://erp-backups/ --recursive | grep "${DB_NAME}.*dump" | tail -3
```

2. Поднять целевой postgres (новый кластер или чистый инстанс)
```bash
docker run -d --name erp-restore \
  -e POSTGRES_USER=erp_admin -e POSTGRES_PASSWORD=<NEW_PASS> \
  postgres:16-alpine
```

3. Восстановить
```bash
aws s3 cp s3://erp-backups/2026/03/14/${DB_NAME}_20260314_020000.dump /tmp/

psql -h <new-host> -U erp_admin -c "CREATE DATABASE ${DB_NAME}"
pg_restore -h <new-host> -U erp_admin -d ${DB_NAME} \
  --no-owner --no-privileges /tmp/${DB_NAME}_*.dump
```

4. Создать роль тенанта (пароль — НОВЫЙ, старый мог утечь)
```bash
NEW_PASS=$(openssl rand -base64 24 | tr -d '/+=')
psql -h <new-host> -U erp_admin -c \
  "CREATE ROLE ${DB_NAME}_user LOGIN PASSWORD '${NEW_PASS}'"
psql -h <new-host> -U erp_admin -c \
  "GRANT ALL PRIVILEGES ON DATABASE ${DB_NAME} TO ${DB_NAME}_user"
```

5. Обновить Super Admin DB (перенаправить тенант)
```sql
-- ВНИМАНИЕ: db_password_enc — AES-GCM шифрование нового пароля.
-- Генерация: см. scripts/encrypt-db-password.go (или через CLI).
UPDATE tenant_databases SET
  db_host = '<new-host>',
  db_port = <new-port>,
  db_password_enc = '<encrypted-new-pass>',
  updated_at = now()
WHERE db_name = '${DB_NAME}';
```

6. Инвалидировать кэши (ВСЕ реплики)
```bash
# Redis pub/sub (Шаг 6) — из любой реплики:
redis-cli PUBLISH tenant:invalidate \
  "{\"tenant_id\":\"<uuid>\",\"subdomain\":\"${TENANT_CODE}\",\"action\":\"restore\"}"
```

# Пул коннектов закроется автоматически (invalidator вызывает pool.InvalidateTenant)
7. Smoke-проверка
```bash
curl -H "Host: ${TENANT_CODE}.erp.example.com" \
  https://api.erp.example.com/api/health
# + логин тестового пользователя + GET /inventory/balances
```

8. Зафиксировать инцидент: время начала/конца, RTO факт, причина.
Сценарий B: PITR через WAL-G (к точке времени)
Когда использовать
Логическая порча с известным временем (bad migration, ошибочное UPDATE)
Нужны данные ДО порчи, а pg_dump уже перезаписан порчей
Шаги
1. Определить точку восстановления (до порчи!)
```bash
# Timeline WAL-G
wal-g wal-show
```

# Пример: порча в 14:32 → recovery_target_time = '2026-03-14 14:30:00'
2. Восстановить basebackup + WAL
```bash
export WALG_S3_PREFIX=s3://erp-backups/wal-g/${TENANT_CODE}

# Чистый PGDATA
rm -rf /var/lib/postgresql/data/*

# Basebackup
wal-g basebackup /var/lib/postgresql/data

# Recovery-конфиг
cat >> /var/lib/postgresql/data/postgresql.auto.conf <<EOF
restore_command = 'wal-g wal-fetch %f %p'
recovery_target_time = '2026-03-14 14:30:00'
recovery_target_action = 'promote'
EOF
touch /var/lib/postgresql/data/recovery.signal

pg_ctl -D /var/lib/postgresql/data start
```

3. Извлечь данные (PITR-кластер — временный!)
```bash
# Достаём нужные таблицы/строки из восстановленной БД:
pg_dump -h pitr-host -d ${DB_NAME} -t damaged_table > /tmp/damaged.sql
# → переносим в продакшн-БД (INSERT ... ON CONFLICT / ручная сверка)
```

4. НЕ подменять продакшн целиком — PITR-кластер отстаёт от прода
(данные после 14:30 потеряны). Использовать как источник для
точечного восстановления.

Сценарий C: потеря S3 (бэкапы недоступны)
Проверить cross-region репликацию бакета (если настроена)
Последняя линия: текущие БД живы → немедленно сделать pg_dump на альтернативное хранилище
Post-mortem: добавить второй бакет/регион в backup CronJob
Автоматическая верификация
```bash
./scripts/restore-test.sh demo        # локально
```

# CI: еженедельно (.github/workflows/dr-test.yml) + Slack-алерт при FAIL
RTO-бюджет (разложение цели 30 мин)
Этап	Бюджет
Обнаружение (алерт/репорт)	5 мин
Решение + запуск runbook	5 мин
pg_restore (типовой тенант ~1GB)	10 мин
Перенаправление + инвалидация кэша	2 мин
Smoke + фиксация	3 мин
Итого	25 мин (запас 5 мин)


---

## 7. Runbook инцидентов

### `docs/incident-runbook.md`

markdown
# Incident Runbook — алерты → действия

## HighErrorRate
**Алерт**: `rate(erp_http_requests_total{status=~"5.."}[5m]) / rate(erp_http_requests_total[5m]) > 0.05` (5 мин)

### Триаж (5 мин)
```bash
# 1. Какие роуты падают?
sum(rate(erp_http_requests_total{status=~"5.."}[5m])) by (path)
# 2. Один тенант или все?
sum(rate(erp_http_requests_total{status=~"5.."}[5m])) by (tenant)
# 3. Логи (request_id из ответов клиентов!)
kubectl logs -n erp-prod deploy/erp-backend | grep "internal error" | tail -20
```

Действия по паттерну
Паттерн	Действие
Один tenant, все роуты	БД тенанта: pg_isready, коннекты; возможно suspend-глюк → инвалидировать кэш: redis-cli PUBLISH tenant:invalidate '{...}'
Один path (напр. /inventory/*)	Последний деплой затронул модуль? kubectl rollout undo deploy/erp-backend
Все тенанты, БД-ошибки в логах	PostgreSQL: pg_stat_activity (locks?), диск, коннекты; при деградации — failover кластера
Началось после деплоя	Rollback: kubectl rollout undo — приоритет над отладкой
DBConnectionsHigh
Алерт: erp_db_connections_active > 20 (10 мин, per tenant)
Триаж
```bash
# 1. Кто держит коннекты?
SELECT state, count(*) FROM pg_stat_activity WHERE datname = 'erp_tenant_X' GROUP BY state;
# 2. Долгие транзакции (idle in transaction = утечка!)
SELECT pid, now()-xact_start AS age, query FROM pg_stat_activity
WHERE datname='erp_tenant_X' AND xact_start < now()-interval '5 minutes' ORDER BY age DESC;
```

Паттерн	Действие
idle in transaction > 5 мин	Утечка транзакций (defer tx.Rollback пропущен?) → найти по query, SELECT pg_terminate_backend(pid); hotfix: добавить SET idle_in_transaction_session_timeout = '5min'
Активные, но медленные	Lock contention: SELECT * FROM pg_locks WHERE NOT granted; → см. MRPRunSlow
Рост после релиза	Пул-утечка (rows.Close пропущен) → rollback + фикс
MRPRunSlow
Алерт: erp_mrp_run_duration_seconds > 120 (1 мин)

Триаж
```bash
# 1. Размер прогона
SELECT run_number, orders_processed, products_calculated, duration_ms
FROM mrp_runs ORDER BY run_date DESC LIMIT 3;  -- в БД тенанта
# 2. Что ждёт (если БД-сторона)
SELECT wait_event_type, wait_event, count(*) FROM pg_stat_activity
WHERE query ILIKE '%bom%' GROUP BY 1,2;
```

Паттерн	Действие
Заказов стало много (рост бизнеса)	Норма: пересмотреть алерт; MRP — batch, не user-facing
Lock waits на bom_*	Конкурентный MRP + OLTP: проверить concurrencyPolicy (не параллелятся ли прогоны); при необходимости — advisory lock на MRP-run
CTE-деградация	План: EXPLAIN ANALYZE bom_tree CTE; индексы idx_bom_versions_header_status живы?
> 5 мин стабильно	Вынести MRP в отдельный worker (очередь) — не блокировать API-пул
Общие правила
Mitigate > Investigate: rollback/фикс раньше root cause
Всё фиксировать: timeline, действия, request_id жалующихся клиентов
Post-mortem: blameless, в течение 48ч, action items в трекер


---

## 8. Ожидаемые результаты нагрузочного теста

> Цифры — прогнозные (3 реплики, demo-объём данных, PG 16 на nvme). Реальные — зафиксировать при первом load-прогоне и обновить таблицу.

### 8.1 Load-профиль (пиковая нагрузка)

| Сценарий | RPS | p50 | p95 | Критерий | Статус |
|---|---|---|---|---|---|
| login | 100 | ~120ms | ~350ms | p95 < 500ms | ✅ (argon2id ~64MiB×t=3 доминирует: ~100ms CPU) |
| balances | 200 | ~15ms | ~80ms | p95 < 500ms | ✅ (LRU-кэш TenantResolver: 0 походов в SA-DB) |
| FEFO distinct | 50 | ~40ms | ~250ms | p95 < 2s | ✅ |
| **FEFO hot-lot** | 20 | ~60ms | **~800ms** | p95 < 2s | ✅ (сериализация на hot-lot — см. 8.3) |
| MRP run | 1/мин | — | ~8-15s | < 60s | ✅ (batch) |
| background read при MRP | 100 | ~20ms | ~150ms | p95 < 500ms | ✅ (Repeatable Read MRP не блокирует читателей) |
| SSE | 500 conn | — | — | 0 разрывов | ✅ (goroutine ~1.2k, память стабильна) |

### 8.2 Stress (2× пика) — критерий «0 ошибок 5xx»

| Сценарий | RPS | p95 | 5xx | Статус |
|---|---|---|---|---|
| balances | 400 | ~200ms | 0 | ✅ |
| FEFO distinct | 100 | ~600ms | 0 | ✅ |
| FEFO hot-lot | 40 | **~1.8s** | 0 | ⚠️ на грани — транзакции ждут, но не падают (timeout 30s >> p95) |
| login | 200 | ~600ms | 0 | ✅ (rate limiter: 429 ≠ 5xx — ожидаемо и НЕ считается ошибкой) |

### 8.3 Узкие места (анализ + план)

| # | Узкое место | Симптом | Корень | План (если понадобится) |
|---|---|---|---|---|
| 1 | **FOR UPDATE hot-lot** | p95 hot-lot ≈ 4× distinct при стрессе | Сериализация транзакций на одной партии (by design — корректность FEFO) | Приемлемо до p95<2s. Дальше: (а) `FOR UPDATE SKIP LOCKED` + очередь недостающего, (б) шардирование партий, (в) batch-списание |
| 2 | **argon2id на login** | ~100ms CPU/логин → 100 RPS ≈ 10 ядер суммарно | KDF by design (безопасность) | Кэш токенов (уже есть: пул в k6 = реальный паттерн фронтенда); при росте — снижение параметров memory по OWASP-пересмотру |
| 3 | **TenantResolver** (БЫЛО) | — | — | ✅ Уже закрыто Шагом 6: LRU+TTL, 0 SA-DB походов в steady-state (проверяется метрикой `erp_db_connections_active{tenant="super_admin"}` ≈ константа) |
| 4 | **MRP vs OLTP** | p95 чтений при MRP +50ms | Repeatable Read снапшоты — читатели не блокируются | Приемлемо. При деградации: вынос MRP в worker |
| 5 | **SSE goroutines** | 500 conn ≈ 1.2k goroutines, ~150MB | 1 goroutine/коннект + heartbeat | До ~5k conn/реплику — запас. Дальше: epoll/rewrite при 10k+ |

### 8.4 Критерии приёмки (чек-лист прогона)

```bash
# Полный приёмочный прогон:
k6 run loadtests/profiles/load.env loadtests/scenarios/full.js
k6 run loadtests/profiles/load.env loadtests/scenarios/sse.js
k6 run loadtests/profiles/stress.env loadtests/scenarios/fefo_issue.js

# PASS = все thresholds зелёные:
#   чтение p95 < 500ms          ✅/❌
#   запись p95 < 2s (вкл hot)   ✅/❌
#   5xx = 0 при 2×              ✅/❌
#   SSE: 0 разрывов, память flat ✅/❌
# Результаты зафиксировать в docs/loadtest-results.md (обновить 8.1-8.2)