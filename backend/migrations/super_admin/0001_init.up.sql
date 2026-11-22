-- ============================================================
-- Super Admin DB: начальная схема
-- ============================================================

-- Перечисление статусов тенанта
CREATE TYPE tenant_status AS ENUM (
    'provisioning',   -- Создаётся (БД мигрируется)
    'active',         -- Работает
    'suspended',      -- Приостановлен (доступ закрыт)
    'terminated'      -- Расторгнут (БД заархивирована)
);

-- Перечисление планов подписки
CREATE TYPE subscription_plan AS ENUM (
    'trial',
    'starter',
    'business',
    'enterprise'
);

-- ============================================================
-- Таблица: tenants
-- ============================================================
CREATE TABLE tenants (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code            VARCHAR(50)  NOT NULL UNIQUE,      -- Внутренний код (напр. "cannery-alpha")
    legal_name      VARCHAR(255) NOT NULL,
    display_name    VARCHAR(255) NOT NULL,
    subdomain       VARCHAR(100) NOT NULL UNIQUE,      -- напр. "alpha" → alpha.app.com
    status          tenant_status     NOT NULL DEFAULT 'provisioning',
    plan            subscription_plan NOT NULL DEFAULT 'trial',

    -- Контакты
    contact_email   VARCHAR(255) NOT NULL,
    contact_phone   VARCHAR(50),

    -- Локализация по умолчанию
    default_locale  VARCHAR(10)  NOT NULL DEFAULT 'ru', -- ru | en | bg
    timezone        VARCHAR(50)  NOT NULL DEFAULT 'Europe/Moscow',

    -- Аудит
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by      VARCHAR(255),
    updated_by      VARCHAR(255),

    -- Мягкое удаление
    deleted_at      TIMESTAMPTZ
);

-- ============================================================
-- Таблица: tenant_databases
-- Хранит параметры подключения к БД каждого тенанта
-- ============================================================
CREATE TABLE tenant_databases (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- Параметры подключения
    db_name         VARCHAR(100) NOT NULL UNIQUE,      -- напр. "erp_tenant_alpha"
    db_host         VARCHAR(255) NOT NULL DEFAULT 'localhost',
    db_port         INTEGER      NOT NULL DEFAULT 5432,
    db_user         VARCHAR(100) NOT NULL,
    db_password_enc TEXT         NOT NULL,             -- Зашифрованный пароль (AES-GCM на app-уровне)

    -- Версия схемы
    schema_version  INTEGER      NOT NULL DEFAULT 0,
    last_migrated_at TIMESTAMPTZ,

    -- Аудит
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT uk_tenant_db UNIQUE (tenant_id)          -- Одна БД на тенант (1:1)
);

CREATE INDEX idx_tenant_databases_db_name ON tenant_databases(db_name);

-- ============================================================
-- Таблица: tenant_audit_log
-- Журнал действий администратора Super Admin
-- ============================================================
CREATE TABLE tenant_audit_log (
    id              BIGSERIAL PRIMARY KEY,
    tenant_id       UUID REFERENCES tenants(id) ON DELETE SET NULL,
    action          VARCHAR(50)  NOT NULL,              -- provisioned, suspended, reactivated, terminated
    performed_by    VARCHAR(255) NOT NULL,
    details         JSONB,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_tenant_audit_tenant_id ON tenant_audit_log(tenant_id);
CREATE INDEX idx_tenant_audit_created   ON tenant_audit_log(created_at);

-- ============================================================
-- Таблица: super_admin_users
-- Пользователи Super Admin панели (отдельно от пользователей тенантов)
-- ============================================================
CREATE TABLE super_admin_users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           VARCHAR(255) NOT NULL UNIQUE,
    password_hash   TEXT         NOT NULL,              -- argon2id
    full_name       VARCHAR(255) NOT NULL,
    role            VARCHAR(20)  NOT NULL DEFAULT 'admin', -- admin | superadmin
    is_active       BOOLEAN      NOT NULL DEFAULT true,
    last_login_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- ============================================================
-- БД Тенанта: Начальная схема — мастер-данные и справочники
-- Формат: golang-migrate
-- ============================================================

-- Включаем расширения
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";      -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS "pgcrypto";        -- доп. крипто-функции

-- ============================================================
-- ENUM-типы
-- ============================================================

-- Тип продукта (специфика консервного производства)
CREATE TYPE product_type AS ENUM (
    'raw_material',     -- Сырьё (овощи, мясо, специи)
    'semi_finished',    -- Полуфабрикат (очищенные, бланшированные)
    'finished_good',    -- Готовая продукция (банка консервов)
    'packaging',        -- Упаковка (банки, крышки, этикетки, коробки)
    'consumable'        -- Вспомогательные материалы (соль, вода техническая)
);

-- Статус продукта
CREATE TYPE product_status AS ENUM (
    'draft',            -- Черновик
    'active',           -- Активен
    'discontinued'      -- Снят с производства
);

-- Статус контрагента
CREATE TYPE partner_status AS ENUM (
    'active',
    'inactive',
    'blacklisted'
);

-- Тип контрагента
CREATE TYPE partner_type AS ENUM (
    'supplier',
    'customer',
    'both'
);

-- Тип склада
CREATE TYPE warehouse_type AS ENUM (
    'raw_materials',    -- Склад сырья
    'finished_goods',   -- Склад готовой продукции
    'packaging',        -- Склад упаковки
    'general',          -- Общего назначения
    'quarantine',       -- Карантинный склад (брак, возврат)
    'transit'           -- Транзитный
);

-- Тип зоны хранения
CREATE TYPE location_type AS ENUM (
    'floor',            -- Напольное хранение
    'rack',             -- Стеллаж
    'shelf',            -- Полка
    'cold',             -- Холодильная камера
    'freezer',          -- Морозильная камера
    'bulk',             -- Бункер (сыпучее сырьё)
    'pallet'            -- Паллетное место
);

-- Уровень температуры хранения
CREATE TYPE storage_temp_class AS ENUM (
    'ambient',          -- Обычные условия (+10...+25°C)
    'cool',             -- Охлаждаемое (0...+10°C)
    'frozen',           -- Морозильное (-18°C и ниже)
    'controlled'        -- Контролируемая влажность
);

-- ============================================================
-- Таблица: organizations
-- Информация о самом предприятии-тенанте (одна запись)
-- ============================================================
CREATE TABLE organizations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    legal_name          VARCHAR(255) NOT NULL,
    short_name          VARCHAR(100),
    legal_address       TEXT,
    actual_address      TEXT,
    tax_id              VARCHAR(50),                    -- ИНН / ЕИК / VAT
    tax_reg_code        VARCHAR(50),                    -- КПП / др. рег. код
    bank_account        VARCHAR(50),
    bank_name           VARCHAR(255),
    bank_swift          VARCHAR(11),

    -- Локализация
    default_locale      VARCHAR(10)  NOT NULL DEFAULT 'ru',
    timezone            VARCHAR(50)  NOT NULL DEFAULT 'Europe/Moscow',
    currency_code       VARCHAR(3)   NOT NULL DEFAULT 'RUB',  -- ISO 4217

    -- Контакты
    phone               VARCHAR(50),
    email               VARCHAR(255),
    website             VARCHAR(255),

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

-- ============================================================
-- Таблица: warehouses
-- Склады предприятия
-- ============================================================
CREATE TABLE warehouses (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                VARCHAR(20)  NOT NULL UNIQUE,   -- Краткий код (WH-01)
    name                VARCHAR(255) NOT NULL,
    warehouse_type      warehouse_type NOT NULL DEFAULT 'general',
    address             TEXT,
    is_active           BOOLEAN      NOT NULL DEFAULT true,

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_warehouses_type   ON warehouses(warehouse_type);
CREATE INDEX idx_warehouses_active ON warehouses(is_active) WHERE is_active = true;

-- ============================================================
-- Таблица: storage_locations
-- Зоны/места хранения внутри склада (иерархия)
-- ============================================================
CREATE TABLE storage_locations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    warehouse_id        UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    parent_id           UUID REFERENCES storage_locations(id) ON DELETE CASCADE, -- Иерархия: зона → стеллаж → полка
    code                VARCHAR(50)  NOT NULL,           -- напр. "A-01-03" (ряд-стеллаж-уровень)
    name                VARCHAR(255),
    location_type       location_type NOT NULL DEFAULT 'rack',
    temp_class          storage_temp_class NOT NULL DEFAULT 'ambient',

    -- Вместимость (для планирования размещения)
    max_pallets         INTEGER,
    max_weight_kg       NUMERIC(12,3),

    is_active           BOOLEAN      NOT NULL DEFAULT true,

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    -- Один код не может повторяться в пределах склада
    CONSTRAINT uk_location_warehouse_code UNIQUE (warehouse_id, code)
);

CREATE INDEX idx_storage_loc_wh        ON storage_locations(warehouse_id);
CREATE INDEX idx_storage_loc_parent    ON storage_locations(parent_id);
CREATE INDEX idx_storage_loc_type      ON storage_locations(location_type);
CREATE INDEX idx_storage_loc_active    ON storage_locations(is_active) WHERE is_active = true;
CREATE INDEX idx_storage_loc_temp      ON storage_locations(temp_class);

-- ============================================================
-- Таблица: uom_categories
-- Категории единиц измерения (для конвертации внутри группы)
-- ============================================================
CREATE TABLE uom_categories (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                VARCHAR(20)  NOT NULL UNIQUE,   -- mass, volume, count, length
    name                VARCHAR(100) NOT NULL,
    description         TEXT,

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

-- ============================================================
-- Таблица: uom_units
-- Единицы измерения с коэффициентами конвертации
-- Каждая единица привязана к категории и имеет factor относительно
-- базовой единицы категории (is_base = true)
-- ============================================================
CREATE TABLE uom_units (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id         UUID NOT NULL REFERENCES uom_categories(id) ON DELETE RESTRICT,
    code                VARCHAR(20)  NOT NULL,           -- kg, g, ton, l, ml, pcs, box
    name                VARCHAR(100) NOT NULL,
    symbol              VARCHAR(10)  NOT NULL,           -- "кг", "л", "шт"
    is_base             BOOLEAN      NOT NULL DEFAULT false,  -- Базовая единица категории
    factor_to_base      NUMERIC(18,9) NOT NULL DEFAULT 1.0,   -- Множитель: unit * factor = base
    is_active           BOOLEAN      NOT NULL DEFAULT true,

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    -- Код уникален в пределах категории
    CONSTRAINT uk_uom_category_code UNIQUE (category_id, code),

    -- Базовая единица должна иметь factor = 1
    CONSTRAINT chk_uom_base_factor CHECK (
        (is_base = true AND factor_to_base = 1.0) OR is_base = false
    )
);

CREATE INDEX idx_uom_units_category ON uom_units(category_id);
CREATE INDEX idx_uom_units_active   ON uom_units(is_active) WHERE is_active = true;

-- ============================================================
-- Таблица: product_categories
-- Иерархия категорий продуктов (self-referencing)
-- ============================================================
CREATE TABLE product_categories (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id           UUID REFERENCES product_categories(id) ON DELETE RESTRICT,
    code                VARCHAR(50)  NOT NULL UNIQUE,
    name                VARCHAR(255) NOT NULL,
    description         TEXT,
    sort_order          INTEGER      NOT NULL DEFAULT 0,
    is_active           BOOLEAN      NOT NULL DEFAULT true,

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_prod_cat_parent ON product_categories(parent_id);
CREATE INDEX idx_prod_cat_active ON product_categories(is_active) WHERE is_active = true;

-- ============================================================
-- Таблица: products
-- Центральная таблица мастер-данных
-- Сырьё, полуфабрикаты, готовая продукция, упаковка
-- ============================================================
CREATE TABLE products (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sku                 VARCHAR(50)  NOT NULL UNIQUE,   -- Артикул
    barcode             VARCHAR(50),                    -- EAN-13 / GS1-128 (для сканирования)
    name                VARCHAR(255) NOT NULL,
    description         TEXT,

    -- Классификация
    category_id         UUID REFERENCES product_categories(id) ON DELETE SET NULL,
    product_type        product_type NOT NULL,
    status              product_status NOT NULL DEFAULT 'draft',

    -- Единицы измерения
    base_uom_id         UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,  -- Базовая ед. учёта
    inventory_uom_id    UUID NOT NULL REFERENCES uom_units(id) ON DELETE RESTRICT,  -- Ед. складского учёта
    procurement_uom_id  UUID REFERENCES uom_units(id) ON DELETE SET NULL,           -- Ед. закупки (может отличаться)

    -- Хранение и срок годности (критично для FEFO)
    shelf_life_days     INTEGER,                        -- Срок годности в днях (null = не регламентирован)
    storage_temp_class  storage_temp_class NOT NULL DEFAULT 'ambient',
    default_location_id UUID REFERENCES storage_locations(id) ON DELETE SET NULL,  -- Предпочтительное место

    -- Физические характеристики
    net_weight_kg       NUMERIC(12,5),                  -- Масса нетто (для готовой продукции)
    gross_weight_kg     NUMERIC(12,5),                  -- Масса брутто
    volume_l            NUMERIC(12,5),                  -- Объём в литрах

    -- Доп. атрибуты (гибкая схема для специфики консервов)
    attributes          JSONB NOT NULL DEFAULT '{}',    -- напр. {"caliber": "320ml", "acidity": "4.2", "variety": "red"}

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

-- Индексы под паттерны запросов
CREATE INDEX idx_products_type           ON products(product_type);
CREATE INDEX idx_products_status         ON products(status);
CREATE INDEX idx_products_category       ON products(category_id);
CREATE INDEX idx_products_barcode        ON products(barcode) WHERE barcode IS NOT NULL;  -- Быстрый поиск по сканеру
CREATE INDEX idx_products_base_uom       ON products(base_uom_id);
CREATE INDEX idx_products_inventory_uom  ON products(inventory_uom_id);
CREATE INDEX idx_products_name_trgm      ON products USING gin (name gin_trgm_ops);       -- Нечёткий поиск по названию
CREATE INDEX idx_products_attributes     ON products USING gin (attributes);              -- Поиск по JSONB-атрибутам

-- ============================================================
-- Таблица: suppliers
-- ============================================================
CREATE TABLE suppliers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                VARCHAR(50)  NOT NULL UNIQUE,
    name                VARCHAR(255) NOT NULL,
    legal_address       TEXT,
    tax_id              VARCHAR(50),
    tax_reg_code        VARCHAR(50),

    -- Контакты
    contact_person      VARCHAR(255),
    phone               VARCHAR(50),
    email               VARCHAR(255),
    website             VARCHAR(255),

    -- Банковские реквизиты
    bank_account        VARCHAR(50),
    bank_name           VARCHAR(255),
    bank_swift          VARCHAR(11),

    -- Бизнес-параметры
    status              partner_status NOT NULL DEFAULT 'active',
    lead_time_days      INTEGER,                        -- Средний срок поставки (для MRP)
    min_order_qty       NUMERIC(18,3),                  -- MOQ
    payment_terms       VARCHAR(100),                   -- напр. "30 days net"

    -- Доп. атрибуты
    attributes          JSONB NOT NULL DEFAULT '{}',

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_suppliers_status    ON suppliers(status);
CREATE INDEX idx_suppliers_name_trgm ON suppliers USING gin (name gin_trgm_ops);

-- ============================================================
-- Таблица: supplier_products
-- Связь поставщик → продукт (что поставщик может поставить)
-- Один продукт может поставляться несколькими поставщиками
-- ============================================================
CREATE TABLE supplier_products (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    supplier_id         UUID NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
    product_id          UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    supplier_sku        VARCHAR(50),                    -- Артикул в системе поставщика
    supplier_barcode    VARCHAR(50),

    -- Цена и упаковка
    unit_price          NUMERIC(14,4) NOT NULL,         -- Цена за ед. закупки
    price_currency      VARCHAR(3)    NOT NULL DEFAULT 'RUB',
    price_valid_from    DATE NOT NULL DEFAULT CURRENT_DATE,
    price_valid_to      DATE,                           -- null = действует

    -- Минимальная партия и кратность
    min_order_qty       NUMERIC(18,3),
    order_multiple      NUMERIC(18,3) NOT NULL DEFAULT 1,  -- Кратность заказа (напр. коробками по 12)

    is_preferred        BOOLEAN NOT NULL DEFAULT false,  -- Предпочитаемый поставщик

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL,

    CONSTRAINT uk_supplier_product UNIQUE (supplier_id, product_id)
);

CREATE INDEX idx_supplier_products_product  ON supplier_products(product_id);
CREATE INDEX idx_supplier_products_pref     ON supplier_products(product_id, is_preferred) WHERE is_preferred = true;
CREATE INDEX idx_supplier_products_price    ON supplier_products(unit_price);

-- ============================================================
-- Таблица: customers
-- ============================================================
CREATE TABLE customers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code                VARCHAR(50)  NOT NULL UNIQUE,
    name                VARCHAR(255) NOT NULL,
    legal_address       TEXT,
    actual_address      TEXT,
    tax_id              VARCHAR(50),
    tax_reg_code        VARCHAR(50),

    -- Контакты
    contact_person      VARCHAR(255),
    phone               VARCHAR(50),
    email               VARCHAR(255),

    -- Банковские реквизиты
    bank_account        VARCHAR(50),
    bank_name           VARCHAR(255),
    bank_swift          VARCHAR(11),

    -- Бизнес-параметры
    status              partner_status NOT NULL DEFAULT 'active',
    payment_terms       VARCHAR(100),
    credit_limit        NUMERIC(14,2),

    -- Доп. атрибуты
    attributes          JSONB NOT NULL DEFAULT '{}',

    -- Аудит
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by          VARCHAR(255) NOT NULL,
    updated_by          VARCHAR(255) NOT NULL
);

CREATE INDEX idx_customers_status    ON customers(status);
CREATE INDEX idx_customers_name_trgm ON customers USING gin (name gin_trgm_ops);

-- ============================================================
-- Таблица: audit_log
-- Глобальный журнал изменений мастер-данных
-- Заполняется через триггеры или на прикладном уровне
-- ============================================================
CREATE TABLE audit_log (
    id                  BIGSERIAL PRIMARY KEY,
    table_name          VARCHAR(100) NOT NULL,
    record_id           UUID NOT NULL,
    action              VARCHAR(20)  NOT NULL,           -- INSERT, UPDATE, DELETE
    changed_by          VARCHAR(255) NOT NULL,
    changed_fields      JSONB,                           -- {"field": {"old": x, "new": y}, ...}
    changed_at          TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_table_record ON audit_log(table_name, record_id);
CREATE INDEX idx_audit_changed_at   ON audit_log(changed_at DESC);
CREATE INDEX idx_audit_changed_by   ON audit_log(changed_by);

-- ============================================================
-- Триггерная функция: автообновление updated_at
-- ============================================================
CREATE OR REPLACE FUNCTION fn_set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Применяем ко всем таблицам с updated_at
CREATE TRIGGER trg_organizations_updated   BEFORE UPDATE ON organizations   FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_warehouses_updated      BEFORE UPDATE ON warehouses      FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_storage_loc_updated     BEFORE UPDATE ON storage_locations FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_uom_cat_updated         BEFORE UPDATE ON uom_categories   FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_uom_units_updated       BEFORE UPDATE ON uom_units        FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_prod_cat_updated        BEFORE UPDATE ON product_categories FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_products_updated        BEFORE UPDATE ON products         FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_suppliers_updated       BEFORE UPDATE ON suppliers        FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_supplier_products_updated BEFORE UPDATE ON supplier_products FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
CREATE TRIGGER trg_customers_updated       BEFORE UPDATE ON customers        FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

-- ============================================================
-- Триггерная функция: аудит изменений (JSONB diff)
-- ============================================================
CREATE OR REPLACE FUNCTION fn_audit_change()
RETURNS TRIGGER AS $$
DECLARE
    changes JSONB := '{}'::jsonb;
    field TEXT;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        -- Сравниваем поля и собираем изменившиеся
        FOR field IN SELECT json_object_keys(to_jsonb(OLD)) LOOP
            IF to_jsonb(OLD)->>field IS DISTINCT FROM to_jsonb(NEW)->>field
               AND field NOT IN ('updated_at') THEN
                changes := changes || jsonb_build_object(
                    field,
                    jsonb_build_object(
                        'old', to_jsonb(OLD)->field,
                        'new', to_jsonb(NEW)->field
                    )
                );
            END IF;
        END LOOP;

        IF changes <> '{}'::jsonb THEN
            INSERT INTO audit_log (table_name, record_id, action, changed_by, changed_fields)
            VALUES (TG_TABLE_NAME, NEW.id, 'UPDATE', NEW.updated_by, changes);
        END IF;
        RETURN NEW;

    ELSIF TG_OP = 'INSERT' THEN
        INSERT INTO audit_log (table_name, record_id, action, changed_by, changed_fields)
        VALUES (TG_TABLE_NAME, NEW.id, 'INSERT', NEW.created_by, to_jsonb(NEW));
        RETURN NEW;

    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO audit_log (table_name, record_id, action, changed_by, changed_fields)
        VALUES (TG_TABLE_NAME, OLD.id, 'DELETE', current_user, to_jsonb(OLD));
        RETURN OLD;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

-- Триггеры аудита на ключевые таблицы
CREATE TRIGGER trg_audit_products   AFTER INSERT OR UPDATE OR DELETE ON products   FOR EACH ROW EXECUTE FUNCTION fn_audit_change();
CREATE TRIGGER trg_audit_suppliers  AFTER INSERT OR UPDATE OR DELETE ON suppliers  FOR EACH ROW EXECUTE FUNCTION fn_audit_change();
CREATE TRIGGER trg_audit_customers  AFTER INSERT OR UPDATE OR DELETE ON customers  FOR EACH ROW EXECUTE FUNCTION fn_audit_change();

-- ============================================================
-- Справочные данные: uom_categories и uom_units (seed)
-- ============================================================
INSERT INTO uom_categories (code, name, description, created_by, updated_by) VALUES
    ('mass',   'Масса',   'Единицы измерения массы',   'system', 'system'),
    ('volume', 'Объём',   'Единицы измерения объёма',  'system', 'system'),
    ('count',  'Количество', 'Штучные единицы',        'system', 'system'),
    ('length', 'Длина',   'Единицы измерения длины',   'system', 'system');

-- Масса: базовая = kg
INSERT INTO uom_units (category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
SELECT c.id, u.code, u.name, u.symbol, u.is_base, u.factor, 'system', 'system'
FROM uom_categories c
CROSS JOIN (VALUES
    ('mass', 'kg',  'Килограмм', 'кг',  true,  1.0),
    ('mass', 'g',   'Грамм',     'г',   false, 0.001),
    ('mass', 'ton', 'Тонна',     'т',   false, 1000.0)
) AS u(cat, code, name, symbol, is_base, factor)
WHERE c.code = u.cat;

-- Объём: базовая = l
INSERT INTO uom_units (category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
SELECT c.id, u.code, u.name, u.symbol, u.is_base, u.factor, 'system', 'system'
FROM uom_categories c
CROSS JOIN (VALUES
    ('volume', 'l',  'Литр',     'л',   true,  1.0),
    ('volume', 'ml', 'Миллилитр','мл',  false, 0.001),
    ('volume', 'm3', 'Кубометр', 'м³',  false, 1000.0)
) AS u(cat, code, name, symbol, is_base, factor)
WHERE c.code = u.cat;

-- Количество: базовая = pcs
INSERT INTO uom_units (category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
SELECT c.id, u.code, u.name, u.symbol, u.is_base, u.factor, 'system', 'system'
FROM uom_categories c
CROSS JOIN (VALUES
    ('count', 'pcs',  'Штука',    'шт',  true,  1.0),
    ('count', 'box',  'Коробка',  'кор', false, 12.0),
    ('count', 'pallet','Паллета', 'пал', false, 960.0),
    ('count', 'case', 'Ящик',     'ящ',  false, 24.0)
) AS u(cat, code, name, symbol, is_base, factor)
WHERE c.code = u.cat;

-- Длина: базовая = m
INSERT INTO uom_units (category_id, code, name, symbol, is_base, factor_to_base, created_by, updated_by)
SELECT c.id, u.code, u.name, u.symbol, u.is_base, u.factor, 'system', 'system'
FROM uom_categories c
CROSS JOIN (VALUES
    ('length', 'm',  'Метр',      'м',   true,  1.0),
    ('length', 'cm', 'Сантиметр', 'см',  false, 0.01),
    ('length', 'mm', 'Миллиметр', 'мм',  false, 0.001)
) AS u(cat, code, name, symbol, is_base, factor)
WHERE c.code = u.cat;