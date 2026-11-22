# Local Runbook — запуск и отладка ERP на Debian 13 (Trixie)

Цель: поднять **всю систему** локально (backend + frontend + PostgreSQL +
Redis + demo-данные), прогнать smoke-проверки каждого модуля и иметь чек-лист
отладки типовых проблем. Рассчитан на чистую Debian 13.

---

## 1. Системные зависимости

```bash
sudo apt update
sudo apt install -y \
  docker.io docker-compose-v2 \
  golang-1.22 go-doc \
  nodejs npm \
  make git curl jq redis-tools \
  postgresql-client-16

# docker без sudo
sudo usermod -aG docker $USER && newgrp docker

# golang-migrate CLI
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
export PATH=$PATH:$(go env GOPATH)/bin

# k6 (для нагрузочных тестов, опционально)
sudo apt install -y k6 2>/dev/null || \
  curl -s https://cli.k6.io/install.sh | sudo bash
```

**Проверка:** `docker --version && go version && node --version` — всё ≥:
Docker 24+, Go 1.22+, Node 18+ (20 рекомендуется).

---

## 2. Клонирование и env

```bash
git clone <repo> && cd <repo>

# Env-файл (адаптируйте пути)
cat > .env.local <<'EOF'
# БД
DB_MAINT_PASS=erp_dev_pass
DB_HOST=localhost
DB_PORT=5432
SUPER_ADMIN_DSN=postgres://erp_admin:erp_dev_pass@localhost:5432/erp_super_admin?sslmode=disable
ENCRYPTION_KEY=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
JWT_SECRET=dev-jwt-secret-change-me

# Redis
RATE_LIMITER_TYPE=redis
REDIS_ADDR=localhost:6379

# Приложение
PORT=8080
TENANT_CACHE_SIZE=1000
TENANT_CACHE_TTL_SEC=60
IDEMPOTENCY_STALE_SEC=60
TENANT_MIGRATIONS_PATH=backend/migrations/tenant

# Demo пароли
SEED_ADMIN_PASSWORD=Demo12345!
SEED_TECHNOLOGIST_PASSWORD=Demo12345!
SEED_STOREKEEPER_PASSWORD=Demo12345!
SEED_PURCHASER_PASSWORD=Demo12345!

# Frontend
GO_API_URL=http://localhost:8080/api
NEXT_PUBLIC_API_URL=http://localhost:8080/api
EOF

export $(grep -v '^#' .env.local | xargs)
```

> ⚠️ `ENCRYPTION_KEY` — ровно 64 hex-символа, иначе `config.Load()` завершится
> с ошибкой.

---

## 3. Быстрый старт (рекомендуемый путь)

```bash
make demo-env
```

Команда: docker-compose (postgres+redis+backend+frontend+prometheus+grafana)
→ миграции Super Admin DB → провижионинг тенанта `demo` → demo-seed → пароли.
В конце печатает логины и URL.

**Доступ:**

| Что | URL |
|---|---|
| Frontend (тенант demo) | http://demo.localhost:3000/ru/login |
| Backend health | http://localhost:8080/health |
| Метрики | http://localhost:8080/metrics |
| Grafana | http://localhost:3001 (admin/admin) |
| PgAdmin-замена | `psql $SUPER_ADMIN_DSN` |

> `*.localhost` браузеры резолвят в 127.0.0.1 — поддомен тенанта работает
> без правки `/etc/hosts`.

---

## 4. Запуск без Docker (отладка backend в IDE)

Иногда нужно гонять Go-код под delve. Тогда БД+Redis в docker, приложение — нет:

```bash
# 1. Только инфраструктура
docker compose -f deployments/docker/docker-compose.yml up -d postgres redis

# 2. Миграции
make migrate-super
cd backend && go run ./cmd/migrate-all    # применит ВСЕ миграции активным тенантам

# Если тенантов ещё нет:
go run ./cmd/tenant-provision --code=demo --legal-name="Demo" \
  --display-name="Demo" --subdomain=demo \
  --contact-email=admin@demo.erp --admin-email=admin@demo.erp \
  --admin-password='Demo12345!' --locale=ru

# 3. Demo-данные
go run ./cmd/migrate-all --seed --tenant-code=demo
go run ./cmd/seed-credentials --tenant-code=demo

# 4. Backend (в отдельном терминале, с env из .env.local)
go run ./cmd/server

# 5. Frontend
cd ../frontend && npm ci && npm run dev
# → http://demo.localhost:3000
```

**Delve:**
```bash
go install github.com/go-delve/delve/cmd/dlv@latest
dlv debug ./cmd/server --headless -l :2345
# В VS Code: launch.json → connect mode, port 2345
```

---

## 5. Smoke-проверка модулей (по очереди)

Каждый блок — 2–3 минуты. `jq` обязателен (`apt install jq`).

### 5.1 Auth + RBAC
```bash
# Логин
TOKEN=$(curl -s -X POST http://localhost:8080/api/auth/login \
  -H 'Host: demo.localhost:8080' -H 'Content-Type: application/json' \
  -d '{"email":"storekeeper@demo.erp","password":"Demo12345!"}' | jq -r .access_token)
[ "$TOKEN" != "null" ] && echo "✅ login" || echo "❌ login"

# /me (permissions)
curl -s http://localhost:8080/api/auth/me \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" \
  | jq '.permissions | length'
# Ожидание: >0; содержит inventory.issue

# RBAC-отказ (storekeeper → admin-эндпоинт = 403)
CODE=$(curl -s -o /dev/null -w '%{http_code}' \
  http://localhost:8080/api/admin/users?limit=1 \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN")
[ "$CODE" = "403" ] && echo "✅ RBAC deny" || echo "❌ RBAC: $CODE"
```

### 5.2 FEFO-триаж (seed-данные)
```bash
curl -s -X POST http://localhost:8080/api/reports/generate \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"type":"fefo_expiry_triage","format":"json","parameters":{}}' \
  | jq '.rows | map(.triage_level) | group_by(.) | map({(.[0]): length}) | add'
# Ожидание: {"expired":1,"critical":1,"urgent":1,...} — из demo-seed
```

### 5.3 Списание + идемпотентность
```bash
# Нужны UUID демо-данных:
PG="psql postgres://erp_admin:erp_dev_pass@localhost:5432/erp_tenant_demo -t -A"
WH=$($PG -c "SELECT id FROM warehouses WHERE code='WH-RAW'")
TOM=$($PG -c "SELECT id FROM products WHERE sku='RM-TOM-001'")
UOM=$($PG -c "SELECT id FROM uom_units WHERE code='kg'")

KEY=$(uuidgen)
BODY="{\"warehouse_id\":\"$WH\",\"issue_reason\":\"production\",
        \"lines\":[{\"product_id\":\"$TOM\",\"quantity\":1,\"uom_id\":\"$UOM\"}]}"

# create draft
DOC=$(curl -s -X POST http://localhost:8080/api/inventory/issues \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H "Idempotency-Key: $KEY" \
  -d "$BODY" | jq -r .id)

# confirm — повтор ОДНИМ ключом = реплей, хендлер не выполняется
curl -s -o /dev/null -w 'confirm#1: %{http_code}\n' -X POST \
  http://localhost:8080/api/inventory/issues/$DOC/confirm \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" \
  -H "Idempotency-Key: $(uuidgen)"
# Ожидание: 204. Остаток L-критичной партии должен уменьшиться (FEFO):
$PG -c "SELECT lot_number, qty_available FROM stock_lots
        WHERE product_id='$TOM' ORDER BY expiry_date NULLS LAST LIMIT 3"
```

### 5.4 BOM + MRP → PO (сквозной)
```bash
# MRP-run (purchaser)
PTOKEN=$(curl -s -X POST http://localhost:8080/api/auth/login \
  -H 'Host: demo.localhost:8080' -H 'Content-Type: application/json' \
  -d '{"email":"purchaser@demo.erp","password":"Demo12345!"}' | jq -r .access_token)

RUN=$(curl -s -X POST http://localhost:8080/api/mrp/runs \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $PTOKEN" \
  -H 'Content-Type: application/json' -d '{}' | jq -r .run_id)
echo "MRP run: $RUN"

# Рекомендации (дефициты: банки 500, крышки 63, этикетки, перец...)
curl -s "http://localhost:8080/api/mrp/runs/$RUN/recommendations?status=draft" \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $PTOKEN" \
  | jq '.total, (.data[0] | {sku: .product_id, qty: .rounded_order_qty, moq: .moq})'

# Approve → создаёт PO (не receipt!)
REC=$(curl -s "http://localhost:8080/api/mrp/runs/$RUN/recommendations?status=draft" \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $PTOKEN" | jq -r '.data[0].id')
curl -s -X POST http://localhost:8080/api/mrp/recommendations/$REC/approve \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $PTOKEN"
# Ожидание: 201 c {"purchase_order_id":..., "po_number":"PO-..."}
# Проверка в БД: SELECT count(*) FROM purchase_orders; → >0
```

### 5.5 Трассируемость (recall)
```bash
# Forward от истёкшей партии томатов
LOT=$($PG -c "SELECT id FROM stock_lots WHERE lot_number='LOT-TOM-EXP'")
curl -s "http://localhost:8080/api/reports/traceability?lot_id=$LOT&direction=forward" \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" \
  | jq '.nodes | map({lot: .lot_number, customer: .shipped_to_customer})'
# Ожидание: LOT-FG-TOM-2401 → RetailX Ltd

# Backward от ГП
FGL=$($PG -c "SELECT id FROM stock_lots WHERE lot_number='LOT-FG-TOM-2401'")
curl -s "http://localhost:8080/api/reports/traceability?lot_id=$FGL&direction=backward" \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" \
  | jq '.nodes | map(.supplier_name) | unique'
# Ожидание: [null, "AgroTrade Ltd", "PackCo", "SaltCom"]
```

### 5.6 WAC
```sql
-- psql: инвариант по всем продуктам
SELECT p.sku, pc.total_qty, pc.avg_cost, pc.total_value,
       round(pc.total_qty * pc.avg_cost - pc.total_value, 4) AS drift
FROM product_costs pc JOIN products p ON p.id = pc.product_id
ORDER BY drift DESC;
-- Ожидание: drift ≈ 0 (±0.001 на округления)
```

### 5.7 SSE (ticket-flow)
```bash
# ticket
TICKET=$(curl -s -X POST http://localhost:8080/api/sse/ticket \
  -H "Host: demo.localhost:8080" -H "Authorization: Bearer $TOKEN" | jq -r .ticket)

# поток (10с, ждём connected + heartbeat)
timeout 10 curl -sN "http://localhost:8080/api/sse?ticket=$TICKET" \
  -H "Host: demo.localhost:8080" | head -5
# Ожидание: "event: connected" затем ": heartbeat"

# Повтор С ТЕМ ЖЕ ticket → 401 (одноразовость)
CODE=$(curl -s -o /dev/null -w '%{http_code}' \
  "http://localhost:8080/api/sse?ticket=$TICKET" -H "Host: demo.localhost:8080")
[ "$CODE" = "401" ] && echo "✅ ticket single-use" || echo "❌ ticket: $CODE"
```

### 5.8 Обслуживание (cron-задачи вручную)
```bash
cd backend && go run ./cmd/maintenance --jobs=expire_lots,refresh_stats,idempotency_sweep
# Затем в psql:
# SELECT job_name, rows_affected, error FROM maintenance_log ORDER BY created_at DESC LIMIT 3;
# Ожидание: expire_lots rows_affected=0 (уже истёкшая партия имеет статус expired
# из seed — проверьте: SELECT status FROM stock_lots WHERE lot_number='LOT-TOM-EXP')
```

### 5.9 Тесты (полный прогон)
```bash
cd backend
go build ./...                            # 0 ошибок — базовая сборка
go run -tags audit scripts/audit/sql_injection_check.go ./internal/...
go test -race -count=1 ./internal/... -short
go test -race -tags integration -count=1 ./internal/infrastructure/database/postgres/... \
  ./internal/application/bom/... ./internal/application/procurement/... \
  ./internal/infrastructure/ratelimit/... ./internal/interfaces/http/middleware/ -run 'TestBOM|TestWAC|TestCancel|TestIdempotency|TestRedis|TestMemory'
# Требует Docker (testcontainers).

cd ../frontend
npm ci
npx tsc --noEmit                          # типы (вкл. generated.ts!)
npm test -- --coverage --watchAll=false
npx playwright install chromium && npx playwright test --project=mobile-chrome
```

### 5.10 Нагрузочный smoke (30 сек)
```bash
# UUID из 5.3 + env-профиль
cd ../loadtests
set -a; source profiles/smoke.env; set +a
k6 run scenarios/balances.js              # p95 < 500ms, 0 errors
k6 run scenarios/fefo_issue.js            # p95 < 2s (distinct и hot-lot)
```

### 5.11 DR-тест (если настроен S3/MinIO)
```bash
# Минимально: поднимите MinIO как S3
docker run -d --name minio -p 9000:9000 -p 9001:9001 \
  -e MINIO_ROOT_USER=test -e MINIO_ROOT_PASSWORD=testtest \
  quay.io/minio/minio server /data --console-address ":9001"
export S3_BUCKET=erp-backups AWS_ACCESS_KEY_ID=test AWS_SECRET_ACCESS_KEY=testtest
./scripts/restore-test.sh demo
```

---

## 6. Отладка типовых проблем

| Симптом | Вероятная причина | Действие |
|---|---|---|
| `ENCRYPTION_KEY must be 64 hex` при старте | Ключ не в env / неверная длина | `echo -n 'yourkey' \| wc -c` → 64; export в той же сессии, где `go run` |
| 404 tenant not found на каждый запрос | Поддомен не резолвится / header Host | `curl -v` с `-H 'Host: demo.localhost:8080'`; браузеры — `demo.localhost` ок; curl НЕ отправляет Host сам — передавайте явно |
| 403 tenant is not active | Провижионинг не завершился / suspend | `psql $SUPER_ADMIN_DSN -c "SELECT code, status FROM tenants"` → статус `active` |
| Пул коннектов: auth failed | **Баг provisioner не применён** (пароль роли ≠ сохранённый) | Проверить фикс из Шага 13: `CreateDatabase(ctx, name, password)`; пересоздать тенанта |
| `relation "bom_headers" does not exist` | Миграция 0007 не применилась | `cd backend && go run ./cmd/migrate-all --dry-run`; затем без `--dry-run` |
| `duplicate key value violates unique constraint "schema_migrations"` | Конфликт версий миграций | `migrate -path ... force <version>` — только если понимаете; лучше пересоздать тенанта |
| psql: `too many clients` | Тесты не закрыли пулы / idle-in-transaction | `SELECT count(*), state FROM pg_stat_activity GROUP BY state`; restart backend |
| FEFO 422 insufficient на корректных остатках | UoM: qty в другой единице | Проверить `uom_units.factor_to_base` и `products.inventory_uom_id`; `SELECT * FROM product_costs` (WAC мог не сработать без прихода) |
| Frontend: типы не совпадают | drift между swagger и generated.ts | `make api-drift-check`; при дрейфе `make generate-api` |
| SSE: 401 через 30 сек | Ticket TTL или heartbeat | Лог backend: `sse client registered`; heartbeat каждые 30с — idle-timeout прокси выше |
| Мобильный склад offline не синхронится | SW не зарегистрирован / Redis недоступен | DevTools → Application → Service Workers; `redis-cli ping`; экран `/mobile/sync` показывает lastError |
| MRP 422 no orders | Нет заказов planned/in_progress | Demo-seed создаёт их; иначе создайте через API |

---

## 7. Полезные SQL-запросы отладки

```sql
-- Подключение: psql postgres://erp_admin:erp_dev_pass@localhost:5432/erp_tenant_demo

-- Инвариант остатков: balances == lots
SELECT
  (SELECT COALESCE(SUM(qty_on_hand),0) FROM stock_balances) AS balances_qty,
  (SELECT COALESCE(SUM(qty_available + qty_reserved),0) FROM stock_lots) AS lots_qty;

-- Активные резервы по заказам (CancelOrder должен обнулять)
SELECT po.order_number, sl.lot_number, r.quantity, sl.qty_reserved
FROM production_order_reservations r
JOIN production_orders po ON po.id = r.order_id
JOIN stock_lots sl ON sl.id = r.lot_id
WHERE r.released_at IS NULL;

-- FEFO-очередь по продукту (что спишется первым)
SELECT lot_number, qty_available, expiry_date, status
FROM stock_lots WHERE product_id = '<uuid>' AND status='active' AND qty_available > 0
ORDER BY expiry_date ASC NULLS LAST, received_at ASC;

-- Идемпотентность: застрявшие processing
SELECT key, endpoint, created_at FROM idempotency_keys
WHERE status='processing' AND created_at < now() - interval '5 minutes';

-- Журнал обслуживания
SELECT * FROM maintenance_log ORDER BY created_at DESC LIMIT 10;

-- WAC-инвариант
SELECT sku, round(total_qty*avg_cost - total_value, 4) AS drift
FROM product_costs pc JOIN products p ON p.id=pc.product_id
WHERE abs(round(total_qty*avg_cost - total_value, 4)) > 0.01;
```

---

## 8. Полная очистка и перезапуск

```bash
docker compose -f deployments/docker/docker-compose.yml down -v
# Удалить тома tenant-БД, если поднимали БД без compose:
psql postgres://erp_admin:erp_dev_pass@localhost:5432/postgres \
  -c "DROP DATABASE IF EXISTS erp_tenant_demo WITH (FORCE);"

# Заново
make demo-env
```

---

## 9. Чек-лист "система полностью работает"

После успешного прохождения ВСЕХ пунктов система считается верифицированной:

- [ ] `make demo-env` завершается без ошибок
- [ ] `GET /health` → `{"status":"ok"}`
- [ ] Логин всех 4 demo-пользователей → 200
- [ ] `/auth/me` возвращает permissions
- [ ] RBAC: storekeeper получает 403 на /api/admin/users
- [ ] FEFO-триаж: expired=1, critical=1, urgent=1 (из seed)
- [ ] Списание: остаток критичной партии уменьшился
- [ ] Идемпотентность: повторный create тем же ключом → replay
- [ ] SSE: connected + heartbeat; повторный ticket → 401
- [ ] MRP run → рекомендации → approve → purchase_orders.count > 0
- [ ] Traceability forward: RetailX в результатах; backward: AgroTrade+SaltCom+PackCo
- [ ] WAC drift ≈ 0 по всем продуктам
- [ ] maintenance_log: 3 job'а без error
- [ ] `go build ./...` + все тесты зелёные
- [ ] `npx tsc --noEmit` без ошибок
- [ ] k6 smoke: p95 в рамках порогов
- [ ] (опц.) restore-test.sh → PASS