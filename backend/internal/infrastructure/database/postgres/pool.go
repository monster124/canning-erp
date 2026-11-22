package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"canning-erp/internal/domain/tenant"
	_ "github.com/lib/pq"
)

// TenantConnectionPool — управляет пулом *sql.DB для каждого тенанта
// Потокобезопасный. Ленивая инициализация подключения при первом обращении.
type TenantConnectionPool struct {
	mu         sync.RWMutex
	connections map[string]*sql.DB   // key: tenant code → *sql.DB
	repo       tenant.SuperAdminRepository
	encryptor  PasswordEncryptor
	logger     *slog.Logger

	// Настройки пула
	maxOpenConns    int
	maxIdleConns    int
	connMaxLifetime time.Duration
	connMaxIdleTime time.Duration
}

type PasswordEncryptor interface {
	Decrypt(ciphertext string) (string, error)
}

func NewTenantConnectionPool(
	repo tenant.SuperAdminRepository,
	encryptor PasswordEncryptor,
	logger *slog.Logger,
) *TenantConnectionPool {
	return &TenantConnectionPool{
		connections:     make(map[string]*sql.DB),
		repo:            repo,
		encryptor:       encryptor,
		logger:          logger,
		maxOpenConns:    25,
		maxIdleConns:    5,
		connMaxLifetime: 30 * time.Minute,
		connMaxIdleTime: 5 * time.Minute,
	}
}

// GetDB — возвращает *sql.DB для указанного тенанта
// Если подключение ещё не создано — лениво инициализирует его
func (p *TenantConnectionPool) GetDB(ctx context.Context, tenantID string) (*sql.DB, error) {
	// 1. Быстрый путь: RLock — проверяем наличие в map
	p.mu.RLock()
	db, ok := p.connections[tenantID]
	p.mu.RUnlock()

	if ok {
		if err := db.PingContext(ctx); err == nil {
			return db, nil
		}
		// Ping упал — закрываем и пересоздаём
		p.removeConnection(tenantID)
	}

	// 2. Медленный путь: Lock — создаём новое подключение
	p.mu.Lock()
	defer p.mu.Unlock()

	// Double-check после получения Lock
	if db, ok := p.connections[tenantID]; ok {
		return db, nil
	}

	// 3. Загружаем конфиг из Super Admin DB
	uid, err := parseUUID(tenantID)
	if err != nil {
		return nil, fmt.Errorf("parse tenant id: %w", err)
	}

	dbCfg, err := p.repo.GetDatabaseConfig(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("get db config for tenant %s: %w", tenantID, err)
	}

	// 4. Проверяем статус тенанта
	t, err := p.repo.GetTenantByID(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("get tenant: %w", err)
	}
	if t.Status != tenant.StatusActive {
		return nil, fmt.Errorf("tenant %s is not active (status: %s)", tenantID, t.Status)
	}

	// 5. Расшифровываем пароль
	dbPassword, err := p.encryptor.Decrypt(dbCfg.DBPasswordEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt db password: %w", err)
	}

	// 6. Формируем DSN
	dsn := fmt.Sprintf("host=%s port=%d user=%s_user password=%s dbname=%s sslmode=disable",
		dbCfg.DBHost, dbCfg.DBPort, dbCfg.DBName, dbPassword, dbCfg.DBName)

	// 7. Открываем подключение
	db, err = sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	// 8. Настраиваем пул
	db.SetMaxOpenConns(p.maxOpenConns)
	db.SetMaxIdleConns(p.maxIdleConns)
	db.SetConnMaxLifetime(p.connMaxLifetime)
	db.SetConnMaxIdleTime(p.connMaxIdleTime)

	// 9. Проверяем подключение
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping tenant db: %w", err)
	}

	// 10. Сохраняем в map
	p.connections[tenantID] = db
	p.logger.Info("tenant db connection established",
		"tenant_id", tenantID,
		"db_name", dbCfg.DBName,
	)

	return db, nil
}

// removeConnection — закрывает и удаляет подключение из map
func (p *TenantConnectionPool) removeConnection(tenantID string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if db, ok := p.connections[tenantID]; ok {
		db.Close()
		delete(p.connections, tenantID)
	}
}

// CloseAll — закрывает все подключения (graceful shutdown)
func (p *TenantConnectionPool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for tenantID, db := range p.connections {
		if err := db.Close(); err != nil {
			p.logger.Error("failed to close tenant db",
				"tenant_id", tenantID,
				"error", err,
			)
		}
		delete(p.connections, tenantID)
	}
}

func (p *TenantConnectionPool) Invalidate(ctx context.Context, tenantID uuid.UUID) error {
	_ = ctx
	p.removeConnection(tenantID.String())
	return nil
}

// InvalidateTenant — принудительно сбрасывает подключение к БД тенанта
// Вызывается при suspend/terminate
func (p *TenantConnectionPool) InvalidateTenant(tenantID string) {
	p.removeConnection(tenantID)
	p.logger.Info("tenant db connection invalidated", "tenant_id", tenantID)
}
