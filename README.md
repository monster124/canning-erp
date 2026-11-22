<<<<<<< HEAD
# canning-erp
=======
Прежде чем выдать план верификации — важная оговорка честности: судя по файловому дереву репозитория, **правки в git не запушены** — там 
всё ещё лежат старые `router.go` (sha cc1d48eb…), `main.go` (96e8429…), `approve.go` (476aed9…), `fefo_service.go` (5feb301…) и `backend/wer.txt`. 
Возможно, вы работали в локальной копии. План ниже рассчитан на вашу локальную версию со всеми правками; перед прогоном убедитесь, что коммитите их — иначе будем дебажить старьё.

---

# 1. Сборка по слоям (порядок зависимостей)

`go build ./...` в Go сам разрешает зависимости, но для **локализации ошибок по слоям** прогоняйте пакеты по-одиночке в этом порядке — первый упавший слой сузит поиск:

```bash
cd backend

# Слой 1: domain (ничего не импортирует из проекта)
go build ./internal/domain/...
go vet  ./internal/domain/...

# Слой 2: infrastructure (→ domain)
go build ./internal/infrastructure/...
go vet  ./internal/infrastructure/...

# Слой 3: application (→ domain + infrastructure-порты)
go build ./internal/application/...
go vet  ./internal/application/...

# Слой 4: interfaces (→ все предыдущие)
go build ./internal/interfaces/...
go vet  ./internal/interfaces/...

# Слой 5: cmd (→ всё)
go build ./cmd/...
go vet  ./cmd/...

# Финал: всё разом + тесты компиляции
go build ./... && go vet ./...
go test -count=1 -run xxx ./...   # компиляция тестов без выполнения

# Полные тесты (unit, без testcontainers)
go test -count=1 -short ./...
```

**Типичные ошибки по слоям (что искать):**
- **слой 1 падает** → несогласованные порты: `FEFOAllocator.AllocateWithConverter` в domain vs реализация в application; `uom.Converter`/`Resolver`-имена.
- **слой 2 падает** → `aes-gcm.go` не удовлетворяет `tenant.PasswordEncryptor` (assertion); пакет `ratelimit` vs `realtime`; старые импорты `database/database/`.
- **слой 3 падает** → `approve.go` (сигнатуры `poRepo`), `fefo_service.go` (дубль-поля, 4-арг `distributeFEFO`), `traceability_service.go` не переехал в `application/report`.
- **слой 4 падает** → `router.go` (объявления до использования, `ServerDeps`-поля), `errors.go` (имена доменных ошибок procurement/uom/adminapp).
- **слой 5 падает** → `main.go` (wiring: несовпадение конструкторов с фактическими сигнатурами — самое частое после переноса).

Дополнительно: `gofmt -l .` — пустой вывод (форматирование), и `go mod tidy && git diff --exit-code go.mod go.sum` — лишних зависимостей нет.

# 2. Чек-лист компиляционных инвариантов (grep)

```bash
cd backend

# ── Артефакты склейки ──
grep -rn "ПОСЛЕ\|// ДО" --include="*.go" . | grep -v "_test.go"
# ожидание: 0 строк (в тестах допустимы, но лучше тоже 0)

# ── MRP approve: legacy-код удалён ──
grep -n "receipt_documents\|receipt_lines" internal/application/mrp/approve.go
# ожидание: 0 строк

# ── ProvisionUseCase: методы не задвоены ──
grep -c "func (uc \*ProvisionUseCase)" internal/application/tenant/provision.go
# ожидание: ровно 1 (Execute/Provision — сколько реальных методов, столько и строк;
# главная проверка — НЕТ дубля одного и того же метода)

# ── FEFO: контракт конвертера ──
grep -rn "AllocateWithConverter" --include="*.go" internal/
# ожидание: ≥3 вхождений:
#   internal/domain/inventory/fefo_service.go      (интерфейс)
#   internal/application/inventory/fefo_service.go (реализация)
#   internal/application/inventory/issue.go        (вызов с прогретым conv)

# ── MRP approve: poRepo на месте ──
grep -n "poRepo" internal/application/mrp/approve.go
# ожидание: ≥3 (поле структуры + конструктор + вызов CreatePO)

# ── AES-GCM на месте ──
grep -rn "NewAESGCMEncryptor" internal/infrastructure/security/
# ожидание: ≥1 определение; в cmd/server/main.go — вызов с обработкой err

# ── Router: кэш вместо repo ──
grep -n "TenantCache" internal/interfaces/http/router.go
# ожидание: ≥1 (TenantResolver(deps.TenantCache, pool))
grep -n "TenantResolver(tenantRepo" internal/interfaces/http/router.go
# ожидание: 0

# ── Порядок middleware: RequestID первым ──
grep -n -A2 "protectedChain := middleware.Chain" internal/interfaces/http/router.go | head -5
# ожидание: middleware.RequestID — первой строкой внутри Chain(...)

# ── SSE: без Bearer ──
grep -n "TicketAuth" internal/interfaces/http/router.go
# ожидание: ≥1 (в sseChain); рядом НЕ должно быть Auth в sseChain

# ── errorMappings: новые домены ──
grep -c "procurement\." internal/interfaces/http/errors.go   # ≥10
grep -c "uom\." internal/interfaces/http/errors.go           # ≥3
grep -c "adminapp\." internal/interfaces/http/errors.go      # ≥2

# ── Двойные папки вычищены ──
ls internal/infrastructure/database/database 2>&1 | grep "No such file"
# ожидание: "No such file or directory"

# ── Мусор ──
ls backend/wer.txt 2>&1   # из корня: No such file or directory
ls github 2>&1            # из корня: No such file or directory (.github — есть)
```

# 3. Smoke-запуск (сокращённый local-runbook)

```bash
# 0. Окружение (docker compose: postgres + redis с healthchecks)
make demo-env

# 1. Миграции (свежий тенант должен дойти до version=13, dirty=false)
cd backend && go run ./cmd/migrate-all
# проверка:
#   docker exec -it <pg> psql -U <user> -d tenant_demo -c \
#     "SELECT version, dirty FROM schema_migrations;"
#   → 13 | false

# 2. Seed (PENDING-SEED-CREDENTIALS → реальные пароли)
go run ./cmd/seed-credentials

# 3. Сервер
go run ./cmd/server
# лог старта: "server starting" port + rate_limiter=memory|redis
```

**5 smoke-блоков по нарастанию wiring-глубины** (каждый ловит свой класс ошибок):

```bash
TENANT="X-Tenant-Slug: demo"
BASE="http://localhost:8080"

# ═══ БЛОК 1: Login (auth-цепочка: RequestID→Recover→CORS→RateLimit→
#               TenantResolver(кэш!)→Auth) ═══
curl -s -X POST $BASE/api/auth/login -H "$TENANT" \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@demo.local","password":"<seed>"}' | jq .
# ожидание: 200 + access_token + user
# ловит: TenantResolver(nil repo), Argon2/JWT wiring, rate-limiter panic

TOKEN="<access_token из блока 1>"

# ═══ БЛОК 2: /api/auth/me (protected-цепочка + Bearer) ═══
curl -s $BASE/api/auth/me -H "$TENANT" -H "Authorization: Bearer $TOKEN" | jq .
# ожидание: 200 + user + permissions
# ловит: домен-изоляцию JWT, GetUserID, permChecker wiring

# ═══ БЛОК 3: FEFO-триаж + balances (read-пути: репо + v_fefo_expiry_triage) ═══
curl -s "$BASE/api/inventory/expiry-triage?limit=5" -H "$TENANT" \
  -H "Authorization: Bearer $TOKEN" | jq '.items[0]'
# ожидание: строки с triage_level + value_at_risk (JOIN product_costs работает)
curl -s "$BASE/api/inventory/balances" -H "$TENANT" \
  -H "Authorization: Bearer $TOKEN" | jq '.items[0]'
# ожидание: qty_available/qty_reserved + WAC-значения
# ловит: TenantConnectionPool, v_stock_valuation/триггеры 0012, RBAC inventory.read

# ═══ БЛОК 4: Issue + Idempotency (глубочайший wiring: FEFO+UoM+tx+idem) ═══
KEY=$(uuidgen); KEY2=$(uuidgen)
# preview (без списания)
curl -s -X POST $BASE/api/inventory/fefo/preview -H "$TENANT" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"product_id":"<pid>","warehouse_id":"<wid>","quantity":25}' | jq .
# ожидание: allocations[] с quantity В ЕДИНИЦАХ ПАРТИИ + uom_id = lot UOM

# мутация с Idempotency-Key
curl -s -X POST $BASE/api/inventory/issues -H "$TENANT" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: $KEY" \
  -d '{"warehouse_id":"<wid>","lines":[{"product_id":"<pid>","quantity":25}]}' | jq .
# ожидание: 201/200

# ПОВТОР с ТЕМ ЖЕ ключом → дедупликация
curl -s -w "%{http_code}" -X POST $BASE/api/inventory/issues -H "$TENANT" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -H "Idempotency-Key: $KEY" \
  -d '{...то же тело...}'
# ожидание: тот же статус/тело, НИ ОДНОГО нового движения в БД:
#   SELECT count(*) FROM stock_movements WHERE created_at > now() - interval '1 min';
# ловит: idemRequired в цепочке, IdempotencyStore wiring, FEFO-транзакцию,
#        UoM-конвертацию (если запрос в т, а партия в кг)

# ═══ БЛОК 5: MRP approve → PurchaseOrder (шаг 12: PO, НЕ receipt) ═══
REC="<id рекомендации из seed/preview>"
curl -s -X POST $BASE/api/mrp/recommendations/$REC/approve -H "$TENANT" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" | jq .
# ожидание: 201 + {"purchase_order_id": "...", "po_number": "PO-..."}
# проверка в БД:
#   SELECT count(*) FROM receipt_documents
#     WHERE notes LIKE 'Auto-generated from MRP%';   → 0 (legacy-код мёртв)
#   SELECT purchase_order_id FROM mrp_recommendations
#     WHERE id = '<REC>';                            → не NULL
# ловит: poRepo wiring, транзакцию, generatePONumber
```

Почему такой порядок: каждый блок добавляет ровно один слой wiring (auth-цепочка → JWT-домены → пул/БД → FEFO+idem-транзакция → межмодульная транзакция MRP→Procurement). 
Падение конкретного блока = конкретный файл (таблица ниже).

# 4. Таблица «если падает X → виноват Y»

| # | Симптом | Виноват файл | Причина |
|---|---|---|---|
| 1 | Паника nil pointer при `POST /api/production/orders/{id}/plan` | `cmd/server/main.go` | `PlanOrderUseCase` получил `nil` вместо `BOMServiceAdapter` 
(заглушка из старого wiring) — в wiring-блоке BOM должен идти ДО production |
| 2 | 401 на ВСЕ tenant-роуты при валидном токене | `internal/interfaces/http/middleware/auth.go` (+ `jwt.go`) | Токен tenant-JWT проверяется superadmin-секретом 
(или наоборот) — домен-изоляция `JWTSecret` vs `JWTSuperAdminSecret` перепутана в `NewJWTManager` |
| 3 | Panic в ticket-store при `GET /api/sse` | `internal/interfaces/http/router.go` | `sseChain` содержит `Auth` (хендлер ждёт ticket, получает Bearer-парсинг) 
или `ticketStore == nil` — не передан в deps |
| 4 | 500 «internal error» на `POST /api/mrp/.../approve` при валидной рекомендации | `internal/interfaces/http/errors.go` | `errorMappings` 
не содержит `procurement.Err*` → доменная ошибка уходит в generic-500; проверьте grep из п.2 |
| 5 | Списание прошло, но остатки не уменьшились / задвоились | `internal/application/inventory/fefo_service.go` | `distributeFEFO` 
пишет `Quantity: take` (единицы запроса) вместо `takeInLotUnits` — при UoM-конверсии расхождение |
| 6 | Повтор issue с тем же Idempotency-Key создаёт второе движение | `internal/interfaces/http/router.go` (+ `middleware/idempotency.go`) | `idemRequired` 
не в цепочке этого роута, или мидлварь стоит ДО `RequirePermission` и 403 не кэшируется — ключ проверяется, но 201-ответ не пишется в store |
| 7 | `POST /api/admin/tenants` даёт 401 с валидным superadmin-токеном | `internal/interfaces/http/router.go` | Роут зарегистрирован под `protectedChain` 
(tenant-Auth) вместо `superAdminChain` — дыра из ранней версии |
| 8 | Login работает 1 раз, потом 429 навсегда | `internal/infrastructure/ratelimit/memory.go` (или wiring в `main.go`) | `RATE_LIMITER_TYPE` 
не читается / limiter-интерфейс без сброса окна; fail-closed LoginGuard при недоступном redis без fail-fast в main |
| 9 (бонус) | Тенант получает данные другого тенанта | `internal/infrastructure/database/postgres/pool.go` + `middleware/tenant_resolver.go` | 
Resolver передаёт `tenantRepo` вместо `tenantCache`, и инвалидация pub/sub не отрабатывает на suspend — резолвится БД suspended-тенанта |
| 10 (бонус) | `migrate-all` падает на 0012 с `dirty=true` | `migrations/tenant/0012_procurement.up.sql` | `ADD CONSTRAINT fk_rec_po` 
до UPDATE-очистки мусорных `purchase_order_id` (порядок блоков 8 нарушен) |

---

**Рекомендуемый полный цикл одного прогона:**

```bash
cd /repo
git status                       # всё закоммичено? правки на месте?
cd backend
gofmt -l . && go build ./... && go test -short ./...   # п.1
bash scripts/invariants.sh       # п.2 (сохраните grep-набор скриптом)
cd .. && make demo-env           # п.3
cd backend && go run ./cmd/migrate-all && go run ./cmd/seed-credentials
go run ./cmd/server              # терминал 1; smoke-блоки 1–5 — терминал 2
```

Если все 5 блоков зелёные — wiring перенесён корректно, и можно переходить к e2e (`cd frontend && npx playwright test`) и нагрузочному smoke (`k6 run loadtests/scenarios/login.js` с профилем smoke.env).

После этого: npm install && npm run build в frontend/ — и фронтенд-часть переноса закрыта. Backend-часть (правки router.go/main.go/fefo/approve/errors.go из ранних пачек + 
миграции 0001–0013 + restруктуризация) — отдельным треком, сводка была в первом аудите.
>>>>>>> 157f628 (Initial commit)
