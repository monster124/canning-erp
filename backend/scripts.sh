#!/usr/bin/env bash
# move-packages.sh — выравнивание структуры пакетов (Промт 1)
# Запуск: cd backend && bash ../move-packages.sh   (или положить в backend/scripts/)
set -euo pipefail

log()  { echo "[mv] $*"; }
skip() { echo "[skip] $* (уже на месте / нет)"; }

# ── 0. Константы ──
D=internal
APP=$D/application
DOM=$D/domain
INF=$D/infrastructure
INT=$D/interfaces/http

# ── 1. domain/inventory → application/inventory (реализация FEFO) ──
# В domain/inventory ДОЛЖЕН остаться ТОЛЬКО интерфейс+types (fefo.go).
# Если в domain лежит реализация — переносим.
if [ -f "$DOM/inventory/fefo_service.go" ]; then
  if grep -q "func (s \*FEFOService)" "$DOM/inventory/fefo_service.go"; then
    # Это реализация → в application
    if [ -f "$APP/inventory/fefo_service.go" ]; then
      echo "❌ КОЛЛИЗИЯ: fefo_service.go существует и в domain, и в application."
      echo "   Оставьте в domain ТОЛЬКО интерфейс FEFOAllocator+types (fefo.go),
             реализацию — в application. Сверьтесь с диалогом (Промт 6 / Шаг 4)."
      exit 1
    fi
    log "domain/inventory/fefo_service.go → application/inventory/ (реализация)"
    mv "$DOM/inventory/fefo_service.go" "$APP/inventory/fefo_service.go"
  else
    skip "domain/inventory/fefo_service.go (оказался интерфейсом — ок)"
  fi
fi
# Убедиться, что интерфейсный файл существует
[ -f "$DOM/inventory/fefo_service.go" ] || [ -f "$DOM/inventory/fefo.go" ] \
  || echo "[warn] в domain/inventory нет fefo.go (интерфейс FEFOAllocator) — докопировать из диалога!"

# ── 2. domain/report → application/report (service + headers) ──
for f in report_service.go headers.go traceability_service.go; do
  if [ -f "$DOM/report/$f" ]; then
    if [ -f "$APP/report/$f" ]; then
      echo "❌ КОЛЛИЗИЯ: $f есть в domain/report и application/report — сверьте версии"
      exit 1
    fi
    log "domain/report/$f → application/report/"
    mv "$DOM/report/$f" "$APP/report/$f"
  fi
done

# ── 3. infrastructure/realtime → infrastructure/ratelimit ──
mkdir -p "$INF/ratelimit"
for f in ratelimit.go memory.go redis.go; do
  if [ -f "$INF/realtime/$f" ]; then
    log "infrastructure/realtime/$f → infrastructure/ratelimit/"
    mv "$INF/realtime/$f" "$INF/ratelimit/$f"
  fi
done

# ── 4. middleware/production_handler.go → handler/ ──
mkdir -p "$INT/handler"
if [ -f "$INT/middleware/production_handler.go" ]; then
  log "middleware/production_handler.go → handler/"
  mv "$INT/middleware/production_handler.go" "$INT/handler/production_handler.go"
fi

# ── 5. interfaces/http/router.go → handler/ (разрыв цикла http←handler) ──
if [ -f "$INT/router.go" ]; then
  log "interfaces/http/router.go → handler/router.go"
  mv "$INT/router.go" "$INT/handler/router.go"
fi
# В корне interfaces/http остаются ТОЛЬКО errors.go и pagination.go
for f in "$INT"/*.go; do
  base=$(basename "$f")
  if [ "$base" != "errors.go" ] && [ "$base" != "pagination.go" ]; then
    log "interfaces/http/$base → handler/ (в корне только errors/pagination)"
    mv "$f" "$INT/handler/$base"
  fi
done

# ── 6. middleware/csrf/ (папка) → middleware/csrf.go (один файл) ──
if [ -d "$INT/middleware/csrf" ]; then
  # Склеиваем все .go подпапки в один файл с package middleware
  # ВНИМАНИЕ: если файлов несколько — это склейка, нужна ручная сверка!
  files=("$INT"/middleware/csrf/*.go)
  if [ ${#files[@]} -eq 1 ]; then
    log "middleware/csrf/$(basename "${files[0]}") → middleware/csrf.go (правь package!)"
    mv "${files[0]}" "$INT/middleware/csrf.go"
    rmdir "$INT/middleware/csrf"
    echo "[!] В csrf.go нужно сменить: package csrf → package middleware"
  else
    echo "❌ middleware/csrf/ содержит ${#files[@]} файлов — склейка!"
    echo "    Оставьте ОДНУ версию (финальную из Шага 2 роадмапа) как csrf.go"
    exit 1
  fi
fi

# ── 7. traceability_service.go: если застрял в infrastructure ──
if [ -f "$INF/report/traceability_service.go" ]; then
  mkdir -p "$APP/report"
  log "infrastructure/.../traceability_service.go → application/report/"
  mv "$INF/report/traceability_service.go" "$APP/report/traceability_service.go"
fi

# ── 8. Чистка пустых директорий ──
find "$D" -type d -empty -delete 2>/dev/null || true

echo ""
echo "✅ Перемещения выполнены. Дальше:"
echo "   1) поправить import-строки по таблице из ответа"
echo "   2) package-заголовки перемещённых файлов (см. предупреждения выше)"
echo "   3) cd backend && go build ./...  — ожидаемы ТОЛЬКО ошибки импортов"
