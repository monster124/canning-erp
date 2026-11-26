package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	
        "github.com/google/uuid"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
)

type DBProvisioner struct {
	superAdminDB *sql.DB    // Подключение к maintenance-БД (postgres)
	migrationsPath string   // Путь к директории миграций тенантов
	dbHost        string
	dbPort        int
	maintenanceUser string // Суперпользователь с правом CREATEDB
	maintenancePass string
}

func NewDBProvisioner(superAdminDB *sql.DB, migrationsPath, host string, port int, maintUser, maintPass string) *DBProvisioner {
	return &DBProvisioner{
		superAdminDB:    superAdminDB,
		migrationsPath:  migrationsPath,
		dbHost:          host,
		dbPort:          port,
		maintenanceUser: maintUser,
		maintenancePass: maintPass,
	}
}

// CreateDatabase — создаёт новую БД через подключение к maintenance-БД
func (p *DBProvisioner) CreateDatabase(ctx context.Context, dbName, password string) error {
	// ВАЖНО: dbName валидируется и формируется в use-case (только [a-z0-9_])
	// Используем параметризованный запрос — CREATE DATABASE не поддерживает $1,
	// поэтому валидируем строго через regex
	if !isValidDBName(dbName) {
		return fmt.Errorf("invalid database name: %s", dbName)
	}

	query := fmt.Sprintf(
		`CREATE DATABASE "%s" WITH OWNER = '%s' ENCODING = 'UTF8' LC_COLLATE = 'C.UTF-8' LC_CTYPE = 'C.UTF-8' TEMPLATE = template0`,
		dbName, p.maintenanceUser,
	)

	_, err := p.superAdminDB.ExecContext(ctx, query)
	if err != nil {
		return fmt.Errorf("create database: %w", err)
	}

	// Создаём отдельную роль для БД тенанта
	roleQuery := fmt.Sprintf(
		`CREATE ROLE "%s_user" LOGIN PASSWORD '%s'`, dbName, password,
	)
	_, err = p.superAdminDB.ExecContext(ctx, roleQuery)
	if err != nil {
		return fmt.Errorf("create role: %w", err)
	}

	// Назначаем права
	grantQuery := fmt.Sprintf(
		`GRANT ALL PRIVILEGES ON DATABASE "%s" TO "%s_user"`,
		dbName, dbName,
	)
	_, err = p.superAdminDB.ExecContext(ctx, grantQuery)
	return err
}

// RunMigrations — накатывает миграции на БД тенанта через golang-migrate
func (p *DBProvisioner) RunMigrations(ctx context.Context, dbName string) (int, error) {
	absPath, err := filepath.Abs(p.migrationsPath)
	if err != nil {
		return 0, fmt.Errorf("resolve migrations path: %w", err)
	}

	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		p.maintenanceUser, p.maintenancePass, p.dbHost, p.dbPort, dbName)

	m, err := migrate.New("file://"+absPath, dsn)
	if err != nil {
		return 0, fmt.Errorf("init migrate: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return 0, fmt.Errorf("run migrations: %w", err)
	}

	version, dirty, err := m.Version()
	if err != nil {
		return 0, fmt.Errorf("get migration version: %w", err)
	}
	if dirty {
		return 0, fmt.Errorf("database %s is in dirty state at version %d", dbName, version)
	}

	return int(version), nil
}

// CreateAdminUser — создаёт первого admin-пользователя в БД тенанта
func (p *DBProvisioner) CreateAdminUser(ctx context.Context, dbName, email, passwordHash, locale string) error {
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		p.dbHost, p.dbPort, p.maintenanceUser, p.maintenancePass, dbName)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("open tenant db: %w", err)
	}
	defer db.Close()

	// Схема 0002: статус через user_roles, а не колонки role/is_active
	userID := uuid.New()
	_, err = db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, full_name, locale, status, created_by, updated_by)
		VALUES ($1, $2, $3, 'Administrator', $4, 'active', 'provision', 'provision')
	`, userID, email, passwordHash, locale)
	if err != nil { return err }

	_, err = db.ExecContext(ctx, `
		INSERT INTO user_roles (user_id, role_id, granted_by)
		SELECT $1, r.id, 'provision' FROM roles r WHERE r.code = 'admin'
	`, userID)

	return err
}

// isValidDBName — строгая валидация имени БД для предотвращения SQL-инъекции
func isValidDBName(name string) bool {
	// Только строчные буквы, цифры и подчёркивание; длина 5-63
	for i, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
		if i == 0 && (r >= '0' && r <= '9') {
			return false // Не может начинаться с цифры
		}
	}
	return len(name) >= 5 && len(name) <= 63
}
