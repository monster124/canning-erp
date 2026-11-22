# Demo-окружение (одна команда)

## Требования
- Docker + docker-compose
- Go 1.22+, make (CLI запускаются из репо; в docker-образе уже собраны)

## Запуск
```bash
make demo-env
```

Что происходит:

docker-compose: postgres, redis, backend, frontend, prometheus, grafana
Миграции Super Admin DB (migrations/super_admin)
Провижионинг тенанта demo: БД erp_tenant_demo + все миграции (0001–0013) + admin-пользователь (argon2id)
Demo-seed (отдельная цепочка tenant-seed): 30 продуктов, 5 поставщиков, 4 BOM, 15 партий, 3 производственных заказа, отгрузка клиенту
Пароли demo-пользователей (argon2id из env)

Доступ
Что	URL
Frontend (тенант demo)	http://demo.localhost:3000/ru/login
Backend health	        http://localhost:8080/health
Grafana             	http://localhost:3001 (admin/admin)

*.localhost резолвится браузерами в 127.0.0.1 — поддомен тенанта
работает без правки hosts. Для других тенантов: make tenant-provision CODE=acme ... → http://acme.localhost:3000.

Пользователи
Email	                Роль	      Что может
admin@demo.erp	        admin	      Всё
technologist@demo.erp	technologist  BOM, производственные заказы
storekeeper@demo.erp	storekeeper	  Склад + мобильный склад
purchaser@demo.erp	    purchaser	  MRP, закупки

Пароли: $(SEED_*_PASSWORD) (dev-дефолт Demo12345!).

Что посмотреть (сценарии demo)
FEFO-триаж (Reports → FEFO): истёкшая LOT-TOM-EXP (50 кг), критичная LOT-TOM-CRIT (+2 дня), срочная LOT-CUC-URG (+6 дней), warning LOT-FG-TOM-2402 (+60 дней)
MRP: запустить прогон → дефициты (этикетки, банки 500 мл, крышки 63 мм, перец, укроп, лук, морковь — намеренно без остатков) → рекомендации с MOQ/кратностью/lead time → «Утвердить» создаёт PO
Производство: PO-DEMO-0001 (planned, с резервами сырья), PO-DEMO-0002 (in_progress, этап «Фасовка» выполняется)
Трассируемость (Reports → Traceability):
Forward LOT-TOM-EXP → PO-DEMO-0000 → LOT-FG-TOM-2401 → RetailX Ltd
Backward LOT-FG-TOM-2401 → томаты (AgroTrade, AG-2024-077) + соль + банки + крышки
Мобильный склад: http://demo.localhost:3000/ru/mobile/scan — скан штрихкода 4600000000017 (Томаты в с/с 320мл)
Себестоимость: v_stock_valuation — WAC по всем продуктам (заполнен триггерами от seed-движений)

Обслуживание (то, что в prod делает K8s CronJob)
`make maintenance   # expire_lots + refresh_stats + idempotency_sweep`

Проверка: SELECT * FROM maintenance_log ORDER BY created_at DESC LIMIT 5;
Сброс
```
docker-compose -f deployments/docker/docker-compose.yml down -v
make demo-env
```

---

## 10. Контрольный чек-лист

| Аспект | Статус | Реализация |
|---|---|---|
| **pg_cron vs K8s** | ✅ | Обоснован отказ: cron.host+рестарт, superuser per-tenant регистрация, managed-PG, наблюдаемость → K8s CronJob + runner |
| `cmd/maintenance` | ✅ | Итерация тенантов из Super Admin DB (parameterized), 3 задачи, `maintenance_log`, exit 1 при сбоях |
| `expire_lots` 03:00 daily | ✅ | K8s CronJob `erp-maintenance-daily` + `concurrencyPolicy: Forbid` + backoffLimit |
| `refresh_stats` hourly | ✅ | `erp-maintenance-hourly` (:15 — не пересекается с бэкапами) |
| `idempotency_sweep` | ✅ | Обещание из Шага 6 выполнено — в daily-джобе |
| `maintenance_log` | ✅ | Миграция 0013 (tenant-цепочка) — доказательство запусков |
| dev-запуск обслуживания | ✅ | `make maintenance` |
| `cmd/migrate-all` | ✅ | Все активные тенанты, golang-migrate up, `schema_version`+`last_migrated_at`, `--dry-run`, `--tenant-code`, exit 1 при сбое (CI-стоп) |
| `--seed` отдельная цепочка | ✅ | `migrations/tenant-seed/` — **не** попадает в migrate-all по умолчанию (иначе demo-данные всем тенантам) |
| `cmd/tenant-provision` | ✅ | CLI над ProvisionUseCase; валидация; wiring паритет с server |
| **Баг 1: CreateAdminUser** | ✅ | Колонки role/is_active не существуют в 0002 → переписан (status + user_roles) |
| **Баг 2: пароль роли** | ✅ | rolePass терялся → передаётся в CreateDatabase; DBUser = `<db>_user` |
| `cmd/seed-credentials` | ✅ | argon2id из env (SQL не умеет ни argon2, ни env); активация pending-пользователей |
| Seed: org/склады/локации | ✅ | 1 org, 3 склада (сырьё/ГП/упаковка), 7 локаций (вкл. cold) |
| Seed: 30 продуктов | ✅ | 9 овощей, 6 специй, 9 упаковки, 2 ПФ, 4 ГП (barcode, net weight) |
| Seed: 5 поставщиков | ✅ | Цены за ед. закупки, MOQ, кратность, lead time, is_preferred |
| Seed: 4 BOM | ✅ | 3 ГП + 1 ПФ → многоуровневый MRP (FG-CUC → SF-MIX → сырьё) |
| Seed: 15 партий | ✅ | FEFO-спектр: expired/-5д, critical/+2д, urgent/+6д, warning/+60д, NULL-сроки |
| Консистентность остатков | ✅ | Партии qty=0 → receipt-движения → триггеры заполняют lots/balances/**WAC** |
| Seed: 3 заказа | ✅ | completed (история+consumptions), planned (с резервами), in_progress (этап running) |
| Seed: пользователи | ✅ | 4 роли; пароли PENDING → seed-credentials (argon2id, env) |
| MRP-параметры | ✅ | safety/MOQ/mult/supplier для ключевых продуктов |
| Трассируемость из коробки | ✅ | LOT-TOM-EXP → PO-0000 → LOT-FG-TOM-2401 → RetailX (forward+backward) |
| Makefile | ✅ | `demo-env`, `tenant-provision`, `seed-tenant`, `maintenance`, `migrate-all` |
| Dockerfile | ✅ | Сборка 5 CLI + COPY в runtime |
| README demo | ✅ | Запуск, доступ (demo.localhost), пользователи, 6 сценариев, сброс |

---

**Шаг 13 выполнен.** Обслуживание плановое и наблюдаемое (K8s CronJob + maintenance_log), CI-зависимости (`migrate-all`, `tenant-provision`) 
реализованы (с закрытием двух латентных багов провижионинга), demo-окружение поднимается одной командой с данными, демонстрирующими все подсистемы.

**Следующий шаг по роадмапа — Шаг 14 (финальный): Нагрузочное тестирование + DR-runbook** (k6-сценарии, критерии приёмки, restore-test.sh, 
RTO/RPO, runbook инцидентов). Готов выдать промт по команде.