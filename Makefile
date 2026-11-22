# =============================================================================
# Canning ERP — корневой Makefile
# Запускать из корня репозитория. Backend живёт в ./backend, frontend в ./frontend.
# =============================================================================

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

# ── Dev-дефолты (переопределяются env / .env; ?= не затирает уже заданное) ──
SUPER_ADMIN_DSN   ?= postgres://erp:erp@localhost:5432/erp_super?sslmode=disable
ENCRYPTION_KEY    ?= 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
DB_MAINT_USER     ?= erp
DB_MAINT_PASS     ?= erp
DB_HOST           ?= localhost
DB_PORT           ?= 5432
BACKEND_URL       ?= http://localhost:8080
FRONTEND_URL      ?= http://localhost:3000

SEED_ADMIN_PASSWORD       ?= ChangeMe_Admin_1
SEED_STOREKEEPER_PASSWORD ?= ChangeMe_Store_1
SEED_PURCHASER_PASSWORD   ?= ChangeMe_Purch_1
SEED_QC_PASSWORD          ?= ChangeMe_QC_1
SEED_PLANNER_PASSWORD     ?= ChangeMe_Plan_1
SEED_TENANT_SLUG          ?= demo
SEED_TENANT_NAME          ?= Demo Cannery
SEED_ADMIN_EMAIL          ?= admin@demo.local

export SUPER_ADMIN_DSN ENCRYPTION_KEY DB_MAINT_USER DB_MAINT_PASS
export DB_HOST DB_PORT BACKEND_URL
export SEED_ADMIN_PASSWORD SEED_STOREKEEPER_PASSWORD SEED_PURCHASER_PASSWORD
export SEED_QC_PASSWORD SEED_PLANNER_PASSWORD

COMPOSE := docker compose -f deployments/docker/docker-compose.yml
GO     := go
BACKEND := backend
FRONTEND := frontend

# =============================================================================
# Help
# =============================================================================
.PHONY: help
help:
	@echo "Canning ERP — цели:"
	@echo "  run                 go run ./cmd/server (из backend/)"
	@echo "  test                unit-тесты Go (-race -short)"
	@echo "  test-integration    интеграционные тесты (-tags integration)"
	@echo "  test-frontend       Jest"
	@echo "  test-e2e            Playwright"
	@echo "  lint                golangci-lint + npm lint + tsc"
	@echo "  migrate-super       миграции super_admin БД"
	@echo "  migrate-all         миграции всех тенантов"
	@echo "  tenant-provision    создать demo-тенанта"
	@echo "  seed-tenant         demo-данные (товары, партии, WAC)"
	@echo "  seed-credentials    заменить PENDING-SEED-CREDENTIALS"
	@echo "  maintenance         VACUUM/ANALYZE (cmd/maintenance)"
	@echo "  demo-env            полный локальный стенд"
	@echo "  generate-api        openapi-typescript → generated.ts"
	@echo "  lint-api            spectral lint swagger.yaml"
	@echo "  api-drift-check     generated.ts vs swagger.yaml"
	@echo "  audit-sql           sql_injection_check.go"
	@echo "  invariants          grep-проверки артефактов склейки"
	@echo "  build               docker-образы backend+frontend"
	@echo "  docker-up           compose up -d"

# =============================================================================
# Run / test / lint
# =============================================================================
.PHONY: run
run:
	cd $(BACKEND) && $(GO) run ./cmd/server

.PHONY: test
test:
	cd $(BACKEND) && $(GO) test -race -short -count=1 ./...

.PHONY: test-integration
test-integration:
	cd $(BACKEND) && $(GO) test -race -count=1 -tags integration ./...

.PHONY: test-frontend
test-frontend:
	cd $(FRONTEND) && npm test -- --watchAll=false

.PHONY: test-e2e
test-e2e:
	cd $(FRONTEND) && npx playwright test

.PHONY: lint
lint:
	cd $(BACKEND) && golangci-lint run ./...
	cd $(FRONTEND) && npm run lint && npm run typecheck

# =============================================================================
# Migrations / provision / seed
# =============================================================================
.PHONY: migrate-super
migrate-super:
	cd $(BACKEND) && $(GO) run ./cmd/migrate --path ./migrations/super_admin --dsn "$(SUPER_ADMIN_DSN)"

.PHONY: migrate-all
migrate-all:
	cd $(BACKEND) && $(GO) run ./cmd/migrate-all

.PHONY: tenant-provision
tenant-provision:
	cd $(BACKEND) && $(GO) run ./cmd/tenant-provision \
		--name "$(SEED_TENANT_NAME)" \
		--slug "$(SEED_TENANT_SLUG)" \
		--admin-email "$(SEED_ADMIN_EMAIL)" \
		--admin-password "$(SEED_ADMIN_PASSWORD)"

.PHONY: seed-tenant
seed-tenant:
	cd $(BACKEND) && $(GO) run ./cmd/migrate \
		--path ./migrations/tenant-seed \
		--dsn "postgres://$(DB_MAINT_USER):$(DB_MAINT_PASS)@$(DB_HOST):$(DB_PORT)/tenant_$(SEED_TENANT_SLUG)?sslmode=disable"

.PHONY: seed-credentials
seed-credentials:
	cd $(BACKEND) && $(GO) run ./cmd/seed-credentials \
		--slug "$(SEED_TENANT_SLUG)" \
		--admin "$(SEED_ADMIN_PASSWORD)" \
		--storekeeper "$(SEED_STOREKEEPER_PASSWORD)" \
		--purchaser "$(SEED_PURCHASER_PASSWORD)" \
		--qc "$(SEED_QC_PASSWORD)" \
		--planner "$(SEED_PLANNER_PASSWORD)"

.PHONY: maintenance
maintenance:
	cd $(BACKEND) && $(GO) run ./cmd/maintenance

# =============================================================================
# Demo environment
# =============================================================================
.PHONY: demo-env
demo-env: docker-up wait-postgres migrate-super tenant-provision seed-tenant seed-credentials
	@echo ""
	@echo "════════════════════════════════════════════════════════"
	@echo "  Demo-стенд готов"
	@echo "  Backend:  $(BACKEND_URL)"
	@echo "  Frontend: $(FRONTEND_URL)"
	@echo "  Tenant:   $(SEED_TENANT_SLUG)"
	@echo "  Логины (пароли — SEED_*_PASSWORD / дефолты Makefile):"
	@echo "    admin@demo.local       $(SEED_ADMIN_PASSWORD)"
	@echo "    storekeeper@demo.local $(SEED_STOREKEEPER_PASSWORD)"
	@echo "    purchaser@demo.local   $(SEED_PURCHASER_PASSWORD)"
	@echo "    qc@demo.local          $(SEED_QC_PASSWORD)"
	@echo "    planner@demo.local     $(SEED_PLANNER_PASSWORD)"
	@echo "════════════════════════════════════════════════════════"

.PHONY: wait-postgres
wait-postgres:
	@echo "waiting for postgres..."
	@for i in $$(seq 1 30); do \
		if $(COMPOSE) exec -T postgres pg_isready -U $(DB_MAINT_USER) >/dev/null 2>&1; then \
			echo "postgres is ready"; exit 0; \
		fi; \
		sleep 1; \
	done; \
	echo "postgres did not become ready in 30s"; exit 1

# =============================================================================
# OpenAPI
# =============================================================================
.PHONY: generate-api
generate-api:
	cd $(FRONTEND) && npm run generate:api

.PHONY: lint-api
lint-api:
	npx --yes @stoplight/spectral-cli lint openapi/swagger.yaml -r openapi/.spectral.yaml

.PHONY: api-drift-check
api-drift-check: generate-api
	@git diff --exit-code -- $(FRONTEND)/src/lib/api/generated.ts \
		|| (echo "api-drift: generated.ts out of date — commit generate-api output"; exit 1)

# =============================================================================
# Audit / invariants
# =============================================================================
.PHONY: audit-sql
audit-sql:
	cd $(BACKEND) && $(GO) run ./scripts/audit/sql_injection_check.go ./...

.PHONY: invariants
invariants:
	@echo "==> glue artifacts (ПОСЛЕ / // ДО)"
	@! grep -rn --include='*.go' -E 'ПОСЛЕ|// ДО' $(BACKEND) \
		|| (echo "FAIL: glue artifacts in Go sources"; exit 1)
	@echo "==> MRP approve must not touch receipt_documents"
	@! grep -n 'receipt_documents\|receipt_lines' $(BACKEND)/internal/application/mrp/approve.go \
		|| (echo "FAIL: legacy receipt inserts in mrp/approve.go"; exit 1)
	@echo "==> AllocateWithConverter present"
	@grep -q 'AllocateWithConverter' $(BACKEND)/internal/application/inventory/fefo_service.go
	@grep -q 'AllocateWithConverter' $(BACKEND)/internal/application/inventory/issue.go
	@echo "==> poRepo in mrp/approve.go"
	@grep -q 'poRepo' $(BACKEND)/internal/application/mrp/approve.go
	@echo "==> NewAESGCMEncryptor present"
	@grep -q 'NewAESGCMEncryptor' $(BACKEND)/internal/infrastructure/security/aes-gcm.go
	@echo "==> TenantCache in router (not repo)"
	@grep -q 'TenantCache' $(BACKEND)/internal/interfaces/http/handler/router.go \
		|| grep -q 'TenantCache' $(BACKEND)/internal/interfaces/http/router.go
	@! grep -n 'TenantResolver(tenantRepo' $(BACKEND)/internal/interfaces/http/handler/router.go \
		$(BACKEND)/internal/interfaces/http/router.go 2>/dev/null \
		|| (echo "FAIL: TenantResolver still takes repo"; exit 1)
	@echo "==> no database/database double dir"
	@! test -d $(BACKEND)/internal/infrastructure/database/database \
		|| (echo "FAIL: leftover database/database/"; exit 1)
	@echo "==> no github/ (must be .github/)"
	@! test -d github || (echo "FAIL: github/ should be .github/"; exit 1)
	@echo "==> no wer.txt"
	@! test -f $(BACKEND)/wer.txt || (echo "FAIL: leftover backend/wer.txt"; exit 1)
	@echo "invariants OK"

# =============================================================================
# Docker
# =============================================================================
.PHONY: build
build:
	docker build -t canning-erp-backend:local -f deployments/docker/Dockerfile $(BACKEND)
	docker build -t canning-erp-frontend:local -f deployments/docker/Front/Dockerfile $(FRONTEND)

.PHONY: docker-up
docker-up:
	$(COMPOSE) up -d --wait

.PHONY: docker-down
docker-down:
	$(COMPOSE) down

# =============================================================================
.PHONY: help run test test-integration test-frontend test-e2e lint \
        migrate-super migrate-all tenant-provision seed-tenant seed-credentials \
        maintenance demo-env wait-postgres \
        generate-api lint-api api-drift-check \
        audit-sql invariants build docker-up docker-down