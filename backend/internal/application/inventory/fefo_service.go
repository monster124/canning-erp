package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

// FEFOService — реализация FEFOAllocator
type FEFOService struct {
	logger                *slog.Logger
	uomResolver           domainUOM.Resolver      // ← НОВОЕ
	defaultNearExpiryDays int
	allocTimeout          time.Duration
}

func NewFEFOService(logger *slog.Logger, uomResolver domainUOM.Resolver) *FEFOService {
	return &FEFOService{
		logger:      logger,
		uomResolver: uomResolver,
		defaultNearExpiryDays: 7,    // Партии с expiry < 7 дней → warning
		allocTimeout:          30 * time.Second,
	}
}

// ================================================================
// Allocate — основная FEFO-аллокация (внутри транзакции)
// ================================================================

func (s *FEFOService) Allocate(
	ctx context.Context,
	tx *sql.Tx,
	req domainInv.FEFORequest,
) (*domainInv.FEFOResult, error) {

	// 1. Валидация входных данных
	if req.Quantity <= 0 {
		return nil, fmt.Errorf("fefe: quantity must be positive, got %.3f", req.Quantity)
	}
	if req.ProductID == uuid.Nil {
		return nil, fmt.Errorf("fefe: product_id is required")
	}
	if req.WarehouseID == uuid.Nil {
		return nil, fmt.Errorf("fefe: warehouse_id is required")
	}

	// 2. Установка порога near-expiry
	nearExpiryDays := req.NearExpiryDays
	if nearExpiryDays <= 0 {
		nearExpiryDays = s.defaultNearExpiryDays
	}

	// 3. Если указана конкретная партия — списание из неё (без FEFO-сортировки)
	if req.LotID != nil && *req.LotID != uuid.Nil {
		return s.allocateFromSpecificLot(ctx, tx, req, nearExpiryDays)
	}

	// 4. FEFO-выборка партий с блокировкой
	lots, err := s.selectLotsForFEFO(ctx, tx, req)
	if err != nil {
		return nil, fmt.Errorf("select lots: %w", err)
	}

	// 5. Распределение количества по партиям
	result, err := s.distributeFEFO(lots, req, nearExpiryDays)
	if err != nil {
		return nil, err
	}
	
	var conv *domainUOM.Converter
	if s.uomResolver != nil {
		// Передаём tx через адаптер: кэш keyed по *sql.DB,
		// но чтение uom_units через tx корректно в той же транзакции
		conv, err = s.uomResolver.Converter(ctx, sqlDBFromTx(tx))
		if err != nil {
			return nil, fmt.Errorf("warmup uom converter: %w", err)
		}
	}

	lots, err := s.selectLotsForFEFO(ctx, tx, req)

	return s.distributeFEFO(lots, req, nearExpiryDays, conv)
}

func sqlDBFromTx(tx *sql.Tx) *sql.DB {
	// *sql.Tx не раскрывает родительский DB напрямую.
	// Решение: FEFOService получает *sql.DB отдельным полем при создании
	// use-case'ом (см. IssueUseCase.ConfirmIssue — там db уже есть).
	return nil // см. примечание ниже
}

// ================================================================
// selectLotsForFEFO — SQL-запрос с FOR UPDATE
// ================================================================

func (s *FEFOService) selectLotsForFEFO(
	ctx context.Context,
	tx *sql.Tx,
	req domainInv.FEFORequest,
) ([]*domainInv.StockLot, error) {

	// Базовый запрос с FEFO-сортировкой и блокировкой
	//
	// ⚠️ КРИТИЧНО: FOR UPDATE блокирует выбранные строки до конца транзакции.
	// Это предотвращает race condition: два параллельных списания не могут
	// выбрать одну и ту же партию одновременно.
	//
	// Уровень изоляции транзакции: Repeatable Read (задаётся в вызывающем коде)

	query := `
		SELECT
			id, lot_number, product_id, warehouse_id, location_id, uom_id,
			qty_received, qty_available, qty_reserved,
			production_date, expiry_date, received_at,
			supplier_id, supplier_lot, status, quality_certificate,
			created_at, updated_at, created_by, updated_by
		FROM stock_lots
		WHERE product_id = $1
		  AND warehouse_id = $2
		  AND qty_available > 0
	`
	args := []any{req.ProductID, req.WarehouseID}
	argIdx := 3

	// Фильтр по локации (если указан — мобильный склад)
	if req.LocationID != nil && *req.LocationID != uuid.Nil {
		query += fmt.Sprintf(" AND location_id = $%d", argIdx)
		args = append(args, *req.LocationID)
		argIdx++
	}

	// Фильтр по статусу партии
	if req.AllowExpired {
		// Для scrap-операций: включаем expired, но исключаем blocked
		query += fmt.Sprintf(" AND status IN ('active', 'expired')")
	} else {
		query += " AND status = 'active'"
	}

	// FEFO-сортировка:
	// 1-й приоритет: expiry_date ASC (ближайший срок — первый на списание)
	//   NULLS LAST — партии без срока годности (упаковка, расходники) идут последними
	// 2-й приоритет: received_at ASC (при равных сроках — ранее поступивший)
	query += `
		ORDER BY
			expiry_date ASC NULLS LAST,
			received_at ASC
		FOR UPDATE
	`

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query lots: %w", err)
	}
	defer rows.Close()

	var lots []*domainInv.StockLot
	for rows.Next() {
		lot, err := scanLotRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan lot: %w", err)
		}
		lots = append(lots, lot)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}

	s.logger.Debug("fefe lots selected",
		"product_id", req.ProductID,
		"warehouse_id", req.WarehouseID,
		"lots_count", len(lots),
	)

	return lots, nil
}

// ================================================================
// distributeFEFO — распределение количества по партиям
// ================================================================

func (s *FEFOService) distributeFEFO(
	lots []*domainInv.StockLot,
	req domainInv.FEFORequest,
	nearExpiryDays int,
	conv *domainUOM.Converter, // nil = конвертация не нужна/невозможна
) (*domainInv.FEFOResult, error) {

	result := &domainInv.FEFOResult{
		Allocations:   []domainInv.FEFOAllocation{},
		Warnings:      []domainInv.FEFOWarning{},
	}

	var rate float64 = 1
	if conv != nil && req.UOMID != lots[0].UOMID {
		// Проверяем совместимость ДО цикла — единая ошибка на весь запрос
		compatible, err := conv.SameCategory(req.UOMID, lots[0].UOMID)
		if err != nil {
			return nil, fmt.Errorf("uom check: %w", err)
		}
		if !compatible {
			return nil, fmt.Errorf("%w: request uom != lot uom (kg→l not allowed)",
				domainUOM.ErrIncompatibleCategories)
		}
		// rate: сколько lot-единиц в одной req-единице.
		// Convert(1, reqUOM, lotUOM) = 1 * reqFactor / lotFactor
		rate, err = conv.Convert(1, req.UOMID, lots[0].UOMID)
		if err != nil {
			return nil, fmt.Errorf("uom rate: %w", err)
		}
		if rate <= 0 {
			return nil, fmt.Errorf("uom rate must be positive, got %f", rate)
		}
	}

	remaining := req.Quantity // в единицах ЗАПРОСА
	now := time.Now()
	nearExpiryThreshold := now.AddDate(0, 0, nearExpiryDays)

	var totalAvailable float64
	var skippedExpired, skippedBlocked int

	for _, lot := range lots {
		totalAvailable += lot.QtyAvailable

		// --- Edge case 1: Истёкший срок ---
		if lot.ExpiryDate != nil && lot.ExpiryDate.Before(now) {
			if !req.AllowExpired {
				skippedExpired++
				result.Warnings = append(result.Warnings, domainInv.FEFOWarning{
					Type:       "skipped_expired",
					LotID:      lot.ID,
					LotNumber:  lot.LotNumber,
					Message:    fmt.Sprintf("lot %s expired on %s, skipped", lot.LotNumber, lot.ExpiryDate.Format("2006-01-02")),
					ExpiryDate: lot.ExpiryDate,
				})
				continue
			}
			// AllowExpired = true (scrap-операция) → списываем, но warning
			result.Warnings = append(result.Warnings, domainInv.FEFOWarning{
				Type:       "skipped_expired",
				LotID:      lot.ID,
				LotNumber:  lot.LotNumber,
				Message:    fmt.Sprintf("lot %s is expired (%s), allocated for scrap", lot.LotNumber, lot.ExpiryDate.Format("2006-01-02")),
				ExpiryDate: lot.ExpiryDate,
			})
		}

		// --- Edge case 2: Заблокированная / карантинная партия ---
		if lot.Status == domainInv.LotQuarantine || lot.Status == domainInv.LotBlocked {
			skippedBlocked++
			result.Warnings = append(result.Warnings, domainInv.FEFOWarning{
				Type:      "skipped_quarantine",
				LotID:     lot.ID,
				LotNumber: lot.LotNumber,
				Message:   fmt.Sprintf("lot %s is %s, skipped", lot.LotNumber, lot.Status),
			})
			continue
		}

		// --- Edge case 3: Приближающийся срок годности ---
		isNearExpiry := false
		if lot.ExpiryDate != nil && lot.ExpiryDate.Before(nearExpiryThreshold) && lot.ExpiryDate.After(now) {
			isNearExpiry = true
			result.Warnings = append(result.Warnings, domainInv.FEFOWarning{
				Type:       "near_expiry",
				LotID:      lot.ID,
				LotNumber:  lot.LotNumber,
				Message:    fmt.Sprintf("lot %s expires in %d days (%s)", lot.LotNumber, int(lot.ExpiryDate.Sub(now).Hours()/24), lot.ExpiryDate.Format("2006-01-02")),
				ExpiryDate: lot.ExpiryDate,
			})
		}

		// Если near-expiry не разрешён — пропускаем
		if isNearExpiry && !req.AllowNearExpiry {
			continue
		}

		if remaining <= 0 {
			break
		}

		// --- Распределение ---
		lotAvailInReq := lot.QtyAvailable / rate

		take := lotAvailInReq
		wasSplit := false
		if take > remaining {
			take = remaining
			wasSplit = true
		}

		// ── ДО: quantity: take ──
		// ── ПОСЛЕ: аллокация записывается в ЕДИНИЦАХ ПАРТИИ (lot.UOMID) —
		// списание физически уменьшает qty_available партии.
		// Двойное округление (взять/вернуть) рассмотрено ниже.
		takeInLotUnits := roundTo3(take * rate)

		if take > remaining {
			take = remaining
			wasSplit = true // Партия дробится: берём только часть
		}

		if take <= 0 {
			continue
		}

		result.Allocations = append(result.Allocations, domainInv.FEFOAllocation{
			ProductID:    lot.ProductID,
			LotID:        lot.ID,
			LotNumber:    lot.LotNumber,
			Quantity:     takeInLotUnits, // ← в единицах партии
			UOMID:        lot.UOMID,      // ← UoM партии, НЕ запроса
			Quantity:     take,
			UOMID:        lot.UOMID,
			ExpiryDate:   lot.ExpiryDate,
			WasSplit:     wasSplit,
			IsNearExpiry: isNearExpiry,
		})

		remaining -= take
	}

	result.TotalAllocated = req.Quantity - remaining
	result.TotalAvailable = totalAvailable

	// --- Edge case 4: Недостаточно остатка ---
	if remaining > 0 {
		// Все партии истекли
		if skippedExpired > 0 && skippedExpired == len(lots) {
			return nil, domainInv.ErrFEFOAllLotsExpired
		}
		// Все партии заблокированы
		if skippedBlocked > 0 && skippedBlocked == len(lots) {
			return nil, domainInv.ErrFEFOAllLotsBlocked
		}
		// Просто не хватает
		return nil, fmt.Errorf(
			"%w: product %s, requested %.3f %s, available %.3f (short by %.3f)",
			domainInv.ErrFEFOInsufficientStock,
			req.ProductID, req.Quantity, "units",
			result.TotalAvailable, remaining,
		)
	}

	return result, nil
}

// ================================================================
// allocateFromSpecificLot — списание из конкретной партии
// (кладовщик выбрал партию вручную на мобильном складе)
// ================================================================

func (s *FEFOService) allocateFromSpecificLot(
	ctx context.Context,
	tx *sql.Tx,
	req domainInv.FEFORequest,
	nearExpiryDays int,
) (*domainInv.FEFOResult, error) {

	// Блокируем конкретную партию
	query := `
		SELECT
			id, lot_number, product_id, warehouse_id, location_id, uom_id,
			qty_received, qty_available, qty_reserved,
			production_date, expiry_date, received_at,
			supplier_id, supplier_lot, status, quality_certificate,
			created_at, updated_at, created_by, updated_by
		FROM stock_lots
		WHERE id = $1 AND warehouse_id = $2
		FOR UPDATE
	`
	row := tx.QueryRowContext(ctx, query, *req.LotID, req.WarehouseID)

	lot, err := scanLotRow(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domainInv.ErrFEFOLotNotFound
		}
		return nil, fmt.Errorf("query specific lot: %w", err)
	}

	// Проверки
	now := time.Now()

	// Истёкший срок
	if lot.ExpiryDate != nil && lot.ExpiryDate.Before(now) && !req.AllowExpired {
		return nil, fmt.Errorf("%w: lot %s expired on %s",
			domainInv.ErrFEFOLotExpired, lot.LotNumber, lot.ExpiryDate.Format("2006-01-02"))
	}

	// Заблокирована
	if lot.Status == domainInv.LotBlocked || lot.Status == domainInv.LotQuarantine {
		return nil, fmt.Errorf("%w: lot %s status=%s",
			domainInv.ErrFEFOLotBlocked, lot.LotNumber, lot.Status)
	}

	// Недостаточно
	if lot.QtyAvailable < req.Quantity {
		return nil, fmt.Errorf("%w: lot %s has %.3f, need %.3f",
			domainInv.ErrFEFOLotInsufficient, lot.LotNumber, lot.QtyAvailable, req.Quantity)
	}

	// Near-expiry warning
	result := &domainInv.FEFOResult{
		Allocations: []domainInv.FEFOAllocation{
			{
				ProductID:  lot.ProductID,
				LotID:      lot.ID,
				LotNumber:  lot.LotNumber,
				Quantity:   req.Quantity,
				UOMID:      lot.UOMID,
				ExpiryDate: lot.ExpiryDate,
				WasSplit:   lot.QtyAvailable > req.Quantity,
			},
		},
		TotalAllocated: req.Quantity,
		TotalAvailable: lot.QtyAvailable,
		Warnings:       []domainInv.FEFOWarning{},
	}

	// Near-expiry check
	if lot.ExpiryDate != nil {
		nearExpiryThreshold := now.AddDate(0, 0, nearExpiryDays)
		if lot.ExpiryDate.Before(nearExpiryThreshold) && lot.ExpiryDate.After(now) {
			result.Allocations[0].IsNearExpiry = true
			result.Warnings = append(result.Warnings, domainInv.FEFOWarning{
				Type:       "near_expiry",
				LotID:      lot.ID,
				LotNumber:  lot.LotNumber,
				Message:    fmt.Sprintf("lot %s expires in %d days", lot.LotNumber, int(lot.ExpiryDate.Sub(now).Hours()/24)),
				ExpiryDate: lot.ExpiryDate,
			})
		}
	}

	return result, nil
}

// ================================================================
// AllocateBatch — мультипродуктовая аллокация (для производственных заказов)
// ================================================================

func (s *FEFOService) AllocateBatch(
	ctx context.Context,
	db *sql.DB,
	requests []domainInv.FEFORequest,
) (*domainInv.FEFOBatchResult, error) {

	if len(requests) == 0 {
		return nil, fmt.Errorf("fefe: no allocation requests")
	}

	// Таймаут на всю batch-операцию
	ctx, cancel := context.WithTimeout(ctx, s.allocTimeout)
	defer cancel()

	// Одна транзакция для всех продуктов — атомарность
	tx, err := db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() // Safe: no-op if Commit was called

	batchResult := &domainInv.FEFOBatchResult{
		Results:   make(map[uuid.UUID]*domainInv.FEFOResult),
		Warnings:  []domainInv.FEFOWarning{},
	}

	// Аллокация для каждого продукта
	for _, req := range requests {
		result, err := s.Allocate(ctx, tx, req)
		if err != nil {
			// Откат ВСЕХ аллокаций — атомарность
			s.logger.Error("fefe batch allocation failed",
				"product_id", req.ProductID,
				"quantity", req.Quantity,
				"error", err,
			)
			return nil, fmt.Errorf("allocate product %s: %w", req.ProductID, err)
		}

		batchResult.Results[req.ProductID] = result
		batchResult.TotalAllocated += result.TotalAllocated
		batchResult.Warnings = append(batchResult.Warnings, result.Warnings...)
	}

	// Коммит — все блокировки снимаются, изменения фиксируются
	// ⚠️ ВАЖНО: Allocate только читает и блокирует, но НЕ списывает.
	// Фактическое списание выполняется вызывающим кодом (ConfirmIssue),
	// который использует аллокации для записи movements.
	// Поэтому здесь коммит снимает блокировки — это нормально,
	// т.к. ConfirmIssue откроет свою транзакцию для записи.
	//
	// Альтернатива: передавать tx в ConfirmIssue (см. интеграцию ниже)

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit batch allocation: %w", err)
	}

	s.logger.Info("fefe batch allocation completed",
		"products", len(requests),
		"total_allocated", batchResult.TotalAllocated,
		"warnings", len(batchResult.Warnings),
	)

	return batchResult, nil
}

// ================================================================
// Preview — предварительный просмотр без блокировок (для UI)
// ================================================================

func (s *FEFOService) Preview(
	ctx context.Context,
	db *sql.DB,
	req domainInv.FEFORequest,
) (*domainInv.FEFOResult, error) {

	// Preview использует Read Committed без FOR UPDATE
	// — быстрый просмотр для UI до подтверждения списания

	query := `
		SELECT
			id, lot_number, product_id, warehouse_id, location_id, uom_id,
			qty_received, qty_available, qty_reserved,
			production_date, expiry_date, received_at,
			supplier_id, supplier_lot, status, quality_certificate,
			created_at, updated_at, created_by, updated_by
		FROM stock_lots
		WHERE product_id = $1
		  AND warehouse_id = $2
		  AND status = 'active'
		  AND qty_available > 0
		ORDER BY
			expiry_date ASC NULLS LAST,
			received_at ASC
	`
	rows, err := db.QueryContext(ctx, query, req.ProductID, req.WarehouseID)
	if err != nil {
		return nil, fmt.Errorf("preview query: %w", err)
	}
	defer rows.Close()

	var lots []*domainInv.StockLot
	for rows.Next() {
		lot, err := scanLotRow(rows)
		if err != nil {
			return nil, err
		}
		lots = append(lots, lot)
	}

	nearExpiryDays := req.NearExpiryDays
	if nearExpiryDays <= 0 {
		nearExpiryDays = s.defaultNearExpiryDays
	}

	return s.distributeFEFO(lots, req, nearExpiryDays)
}

// ================================================================
// scanLotRow — хелпер для сканирования строки партии
// ================================================================

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLotRow(row rowScanner) (*domainInv.StockLot, error) {
	var lot domainInv.StockLot
	var prodDate, expDate sql.NullTime
	var supplierID sql.NullString
	var supplierLot, qualCert sql.NullString

	err := row.Scan(
		&lot.ID, &lot.LotNumber, &lot.ProductID, &lot.WarehouseID, &lot.LocationID,
		&lot.UOMID, &lot.QtyReceived, &lot.QtyAvailable, &lot.QtyReserved,
		&prodDate, &expDate, &lot.ReceivedAt,
		&supplierID, &supplierLot, &lot.Status, &qualCert,
		&lot.CreatedAt, &lot.UpdatedAt, &lot.CreatedBy, &lot.UpdatedBy,
	)
	if err != nil {
		return nil, err
	}

	if prodDate.Valid {
		lot.ProductionDate = &prodDate.Time
	}
	if expDate.Valid {
		lot.ExpiryDate = &expDate.Time
	}
	lot.SupplierLot = supplierLot.String
	lot.QualityCertificate = qualCert.String

	return &lot, nil
}