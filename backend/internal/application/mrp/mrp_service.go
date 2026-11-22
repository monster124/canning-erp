package mrp

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"time"

	domainMRP "canning-erp/internal/domain/mrp"
	"github.com/google/uuid"
)

type MRPService struct {
	repo     domainMRP.Repository
	exploder domainMRP.BOMExploder
	uomResolver domainUOM.Resolver        // ← НОВОЕ
	logger   *slog.Logger
	timeout  time.Duration
}

func NewMRPService(
	repo domainMRP.Repository,
	exploder domainMRP.BOMExploder,
	logger *slog.Logger,
) *MRPService {
	return &MRPService{
		repo:     repo,
		exploder: exploder,
		logger:   logger,
		timeout:  5 * time.Minute, // MRP может быть долгим
	}
}

// ================================================================
// Run — основной MRP-прогон
// ================================================================

func (s *MRPService) Run(
	ctx context.Context,
	db *sql.DB,
	req domainMRP.RunRequest,
	runBy string,
) (*domainMRP.RunResult, error) {

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	startTime := time.Now()

	// ── Phase 0: Создание заголовка прогона ──

	horizon := req.PlanningHorizonDays
	if horizon <= 0 {
		horizon = 30
	}

	includeStatuses := req.IncludeStatusList
	if len(includeStatuses) == 0 {
		includeStatuses = []string{"planned", "in_progress"}
	}

	plannedFrom := time.Now()
	if req.PlannedFromDate != nil {
		plannedFrom = *req.PlannedFromDate
	}
	plannedTo := plannedFrom.AddDate(0, 0, horizon)

	run := &domainMRP.MRPRun{
		ID:                    uuid.New(),
		RunNumber:             generateRunNumber(),
		RunDate:               time.Now(),
		PlanningHorizonDays:   horizon,
		PlannedFromDate:       plannedFrom,
		PlannedToDate:         plannedTo,
		IncludeStatusList:     includeStatuses,
		DefaultSafetyStockDays: 3,
		DefaultNearExpiryDays:  7,
		Status:                domainMRP.RunRunning,
		StartedAt:             startTime,
		ParametersSnapshot: map[string]any{
			"horizon_days":      horizon,
			"include_statuses":  includeStatuses,
			"planned_from":      plannedFrom.Format("2006-01-02"),
			"planned_to":        plannedTo.Format("2006-01-02"),
		},
		CreatedBy: runBy,
	}

	if err := s.repo.CreateRun(ctx, db, run); err != nil {
		return nil, fmt.Errorf("create mrp run: %w", err)
	}

	// Обработка ошибок с обновлением статуса прогона
	failRun := func(err error) (*domainMRP.RunResult, error) {
		_ = s.repo.UpdateRunStatus(ctx, db, run.ID, domainMRP.RunFailed, err.Error(), domainMRP.RunStats{})
		s.logger.Error("mrp run failed", "run_id", run.ID, "error", err)
		return nil, err
	}

	// ── Phase 1: Сбор производственных заказов ──

	orders, err := s.collectProductionOrders(ctx, db, includeStatuses, plannedFrom, plannedTo)
	if err != nil {
		return failRun(fmt.Errorf("collect orders: %w", err))
	}

	if len(orders) == 0 {
		return failRun(domainMRP.ErrNoOrdersToProcess)
	}

	s.logger.Info("mrp phase 1: orders collected",
		"run_id", run.ID, "orders", len(orders))

	// ── Phase 2: BOM Explosion ──

	// Агрегация gross requirements по продуктам и датам
	grossReqs, err := s.explodeBOMs(ctx, db, orders)
	if err != nil {
		return failRun(fmt.Errorf("bom explosion: %w", err))
	}

	s.logger.Info("mrp phase 2: bom explosion completed",
		"run_id", run.ID, "gross_requirements", len(grossReqs))

	// ── Phase 3: Net Calculation ──

	// Сбор текущих остатков, резервов и входящих поставок
	netReqs, err := s.calculateNetRequirements(ctx, db, run.ID, grossReqs)
	if err != nil {
		return failRun(fmt.Errorf("net calculation: %w", err))
	}

	s.logger.Info("mrp phase 3: net requirements calculated",
		"run_id", run.ID, "net_requirements", len(netReqs))

	// Сохранение требований
	if err := s.repo.BatchInsertRequirements(ctx, db, netReqs); err != nil {
		return failRun(fmt.Errorf("save requirements: %w", err))
	}

	// ── Phase 4: Рекомендации к закупке ──

	recommendations, err := s.generateRecommendations(ctx, db, run.ID, netReqs)
	if err != nil {
		return failRun(fmt.Errorf("generate recommendations: %w", err))
	}

	s.logger.Info("mrp phase 4: recommendations generated",
		"run_id", run.ID, "recommendations", len(recommendations))

	if err := s.repo.BatchInsertRecommendations(ctx, db, recommendations); err != nil {
		return failRun(fmt.Errorf("save recommendations: %w", err))
	}

	// ── Phase 5: Завершение ──

	duration := time.Since(startTime)
	stats := domainMRP.RunStats{
		OrdersProcessed:         len(orders),
		ProductsCalculated:      countUniqueProducts(netReqs),
		RecommendationsGenerated: len(recommendations),
		TotalValue:              sumTotalCost(recommendations),
		DurationMs:              duration.Milliseconds(),
	}

	if err := s.repo.UpdateRunStatus(ctx, db, run.ID, domainMRP.RunCompleted, "", stats); err != nil {
		return nil, fmt.Errorf("update run status: %w", err)
	}

	result := &domainMRP.RunResult{
		RunID:              run.ID,
		RunNumber:          run.RunNumber,
		OrdersProcessed:    stats.OrdersProcessed,
		ProductsCalculated: stats.ProductsCalculated,
		Recommendations:    stats.RecommendationsGenerated,
		TotalValue:         stats.TotalValue,
		DurationMs:         stats.DurationMs,
	}

	s.logger.Info("mrp run completed",
		"run_id", run.ID,
		"orders", stats.OrdersProcessed,
		"products", stats.ProductsCalculated,
		"recommendations", stats.RecommendationsGenerated,
		"total_value", stats.TotalValue,
		"duration_ms", stats.DurationMs,
	)

	return result, nil
}

// ================================================================
// Phase 1: Сбор производственных заказов
// ================================================================

type productionOrderDemand struct {
	OrderID       uuid.UUID
	OrderNumber   string
	ProductID     uuid.UUID
	PlannedQty    float64
	UOMID         uuid.UUID
	NeedByDate    time.Time
	Status        string
	Priority      int
}

func (s *MRPService) collectProductionOrders(
	ctx context.Context,
	db *sql.DB,
	includeStatuses []string,
	fromDate, toDate time.Time,
) ([]productionOrderDemand, error) {

	// Формируем placeholders для IN-клаузы
	statusArgs := make([]any, len(includeStatuses))
	statusPlaceholders := make([]string, len(includeStatuses))
	for i, st := range includeStatuses {
		statusArgs[i] = st
		statusPlaceholders[i] = fmt.Sprintf("$%d", i+1)
	}

	query := fmt.Sprintf(`
		SELECT id, order_number, product_id, planned_qty, uom_id,
		       COALESCE(planned_end_date, planned_start_date, CURRENT_DATE + INTERVAL '7 days') AS need_by_date,
		       status::text, priority
		FROM production_orders
		WHERE status IN (%s)
		  AND COALESCE(planned_end_date, planned_start_date, CURRENT_DATE) >= $%d
		  AND COALESCE(planned_end_date, planned_start_date, CURRENT_DATE) <= $%d
		ORDER BY priority ASC, planned_start_date ASC
	`, joinPlaceholders(statusPlaceholders), len(includeStatuses)+1, len(includeStatuses)+2)

	args := append(statusArgs, fromDate, toDate)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query production orders: %w", err)
	}
	defer rows.Close()

	var orders []productionOrderDemand
	for rows.Next() {
		var o productionOrderDemand
		var needBy time.Time
		if err := rows.Scan(&o.OrderID, &o.OrderNumber, &o.ProductID,
			&o.PlannedQty, &o.UOMID, &needBy, &o.Status, &o.Priority); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		o.NeedByDate = needBy
		orders = append(orders, o)
	}

	return orders, rows.Err()
}

// ================================================================
// Phase 2: BOM Explosion
// ================================================================

// grossRequirement — агрегированная валовая потребность по продукту
type grossRequirement struct {
	ProductID    uuid.UUID
	UOMID        uuid.UUID
	TotalQty     float64
	NeedByDate   time.Time
	BOMLevel     int
	ParentProductID *uuid.UUID
	OrderID      *uuid.UUID
	OrderNumber  string
	OperationType string
	ScrapFactor  float64
}

func (s *MRPService) explodeBOMs(
	ctx context.Context,
	db *sql.DB,
	orders []productionOrderDemand,
) ([]grossRequirement, error) {

    conv, err := s.uomResolver.Converter(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("uom converter: %w", err)
	}
	inventoryUOMCache := make(map[uuid.UUID]uuid.UUID) // productID → inventoryUOMID

	getInventoryUOM := func(productID uuid.UUID) (uuid.UUID, error) {
		if uomID, ok := inventoryUOMCache[productID]; ok {
			return uomID, nil
		}
		uoms, err := s.uomResolver.ProductUOMs(ctx, db, productID)
		if err != nil {
			return uuid.Nil, err
		}
		inventoryUOMCache[productID] = uoms.InventoryUOMID
		return uoms.InventoryUOMID, nil
	}

	type aggKey struct {
		productID uuid.UUID
		date      string
	}
	aggMap := make(map[aggKey]*grossRequirement)

	for _, order := range orders {
		components, err := s.exploder.Explode(ctx, db, order.ProductID, order.PlannedQty)
		if err != nil {
			s.logger.Warn("bom explosion failed", "order_id", order.OrderID, "error", err)
			continue
		}

		for _, comp := range components {
			// ── НОВОЕ: конвертация BOM-единицы → inventory_uom ──
			// BOM-линия может быть в kg, а склад учитывает продукт в ton.
			// Весь дальнейший конвейер (net-расчёт, рекомендации)
			// работает в inventory_uom — единая валюта измерения.
			invUOM, err := getInventoryUOM(comp.ProductID)
			if err != nil {
				s.logger.Warn("get inventory uom failed, using bom uom as-is",
					"product_id", comp.ProductID, "error", err)
				invUOM = comp.UOMID
			}

			qty := comp.Quantity
			lineUOM := comp.UOMID
			if comp.UOMID != invUOM {
				converted, err := conv.Convert(comp.Quantity, comp.UOMID, invUOM)
				if err != nil {
					// Кросс-категория в BOM — ошибка данных, логируем и пропускаем
					// компонент (MRP не должен падать целиком из-за одной строки)
					s.logger.Error("uom conversion failed for bom component",
						"product_id", comp.ProductID,
						"from_uom", comp.UOMID,
						"to_uom", invUOM,
						"error", err,
					)
					continue
				}
				qty = converted
				lineUOM = invUOM
			}

			key := aggKey{
				productID: comp.ProductID,
				date:      order.NeedByDate.Format("2006-01-02"),
			}

			existing, ok := aggMap[key]
			if !ok {
				aggMap[key] = &grossRequirement{
					ProductID:       comp.ProductID,
					UOMID:           lineUOM, // ← inventory_uom
					TotalQty:        qty,
					// ...
				}
			} else {
				// Все строки уже в inventory_uom — сложение корректно
				existing.TotalQty += qty
			}
		}
	}

	// Карта агрегации: key = productID → список требований
	type aggKey struct {
		productID uuid.UUID
		date      string // YYYY-MM-DD
	}
	aggMap := make(map[aggKey]*grossRequirement)

	for _, order := range orders {
		// Разворачиваем BOM для готового продукта
		components, err := s.exploder.Explode(ctx, db, order.ProductID, order.PlannedQty)
		if err != nil {
			// Если BOM не найден — пропускаем с предупреждением
			s.logger.Warn("bom explosion failed for order",
				"order_id", order.OrderID,
				"product_id", order.ProductID,
				"error", err,
			)
			continue
		}

		for _, comp := range components {
			key := aggKey{
				productID: comp.ProductID,
				date:      order.NeedByDate.Format("2006-01-02"),
			}

			existing, ok := aggMap[key]
			if !ok {
				aggMap[key] = &grossRequirement{
					ProductID:       comp.ProductID,
					UOMID:           comp.UOMID,
					TotalQty:        comp.Quantity,
					NeedByDate:      order.NeedByDate,
					BOMLevel:        comp.BOMLevel,
					ParentProductID: &comp.ParentProductID,
					OrderID:         &order.OrderID,
					OrderNumber:     order.OrderNumber,
					OperationType:   comp.OperationType,
					ScrapFactor:     comp.ScrapFactor,
				}
			} else {
				existing.TotalQty += comp.Quantity
			}
		}
	}

	// Конвертируем map в slice
	var reqs []grossRequirement
	for _, gr := range aggMap {
		reqs = append(reqs, *gr)
	}

	return reqs, nil
}

// ================================================================
// Phase 3: Net Calculation
// ================================================================

func (s *MRPService) calculateNetRequirements(
	ctx context.Context,
	db *sql.DB,
	runID uuid.UUID,
	grossReqs []grossRequirement,
) ([]domainMRP.MRPRequirement, error) {

	// 1. Сбор входящих поставок (кэшируем для прогона)
	incomingSupplies, err := s.collectIncomingSupplies(ctx, db, runID, grossReqs)
	if err != nil {
		return nil, fmt.Errorf("collect incoming supplies: %w", err)
	}

	// Сохраняем incoming supplies
	if len(incomingSupplies) > 0 {
		if err := s.repo.BatchInsertIncomingSupplies(ctx, db, incomingSupplies); err != nil {
			s.logger.Warn("failed to save incoming supplies", "error", err)
		}
	}

	// 2. Для каждого gross requirement: вычисляем net
	var netReqs []domainMRP.MRPRequirement

	// Группируем по продукту для получения on-hand и reserved
	productIDs := getUniqueProductIDs(grossReqs)
	stockMap, err := s.getStockPositions(ctx, db, productIDs)
	if err != nil {
		return nil, fmt.Errorf("get stock positions: %w", err)
	}

	// Группируем incoming supplies по продукту
	incomingByProduct := groupIncomingByProduct(incomingSupplies)

	for _, gr := range grossReqs {
		stock := stockMap[gr.ProductID]
		incoming := incomingByProduct[gr.ProductID]

		onHand := stock.qtyAvailable
		reserved := stock.qtyReserved
		incomingQty := incoming

		// Net = gross − on_hand − incoming + reserved
		// (reserved прибавляем обратно, т.к. on_hand уже включает reserved в qty_on_hand,
		//  а qty_available = qty_on_hand − qty_reserved)
		// Корректный расчёт:
		//   available_for_new_demand = qty_available (on_hand − reserved)
		//   net = gross − available_for_new_demand − incoming
		//   = gross − (on_hand − reserved) − incoming
		//   = gross − on_hand + reserved − incoming

		net := gr.TotalQty - onHand + reserved - incomingQty

		// Net не может быть отрицательным (если остатков больше, чем спрос)
		if net < 0 {
			net = 0
		}

		req := domainMRP.MRPRequirement{
			ID:              uuid.New(),
			RunID:           runID,
			ProductID:       gr.ProductID,
			UOMID:           gr.UOMID,
			BOMLevel:        gr.BOMLevel,
			ParentProductID: gr.ParentProductID,
			RequirementType: domainMRP.ReqNet,
			GrossQty:        gr.TotalQty,
			OnHandQty:       onHand,
			IncomingQty:     incomingQty,
			ReservedQty:     reserved,
			NetQty:          net,
			NeedByDate:      gr.NeedByDate,
			DemandSource:    domainMRP.DemandProductionOrder,
			SourceOrderID:   gr.OrderID,
			SourceDetails: map[string]any{
				"order_number":    gr.OrderNumber,
				"operation_type":  gr.OperationType,
				"scrap_factor":    gr.ScrapFactor,
				"bom_level":       gr.BOMLevel,
			},
		}

		// Earliest order date = need_by − lead_time (заполняется в Phase 4)
		netReqs = append(netReqs, req)
	}

	return netReqs, nil
}

// collectIncomingSupplies — сбор ожидаемых поступлений
func (s *MRPService) collectIncomingSupplies(
	ctx context.Context,
	db *sql.DB,
	runID uuid.UUID,
	grossReqs []grossRequirement,
) ([]domainMRP.MRPIncomingSupply, error) {

	productIDs := getUniqueProductIDs(grossReqs)
	if len(productIDs) == 0 {
		return nil, nil
	}

	// Запрос: находим все ожидаемые поступления для нужных продуктов
	// Источники: receipt_documents (draft/confirmed, но не полученные),
	//            production_orders (planned/in_progress — готовая продукция)
	args := make([]any, 0, len(productIDs))
	placeholders := make([]string, len(productIDs))
	for i, pid := range productIDs {
		args = append(args, pid)
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}

	query := fmt.Sprintf(`
		-- Входящие поставки от поставщиков (draft receipt documents)
		SELECT
			rl.product_id,
			rl.uom_id,
			SUM(rl.quantity) AS qty,
			MIN(rd.doc_date) AS expected_date,
			'receipt' AS source_type,
			rd.id AS source_id,
			rd.doc_number AS source_ref
		FROM receipt_lines rl
		JOIN receipt_documents rd ON rd.id = rl.receipt_id
		WHERE rd.status = 'draft'
		  AND rl.product_id IN (%s)
		GROUP BY rl.product_id, rl.uom_id, rd.id, rd.doc_number

		UNION ALL

		-- Ожидаемая готовая продукция от производства
		SELECT
			po.product_id,
			po.uom_id,
			SUM(po.planned_qty - po.actual_qty) AS qty,
			MIN(COALESCE(po.planned_end_date, po.planned_start_date, CURRENT_DATE)) AS expected_date,
			'production' AS source_type,
			po.id AS source_id,
			po.order_number AS source_ref
		FROM production_orders po
		WHERE po.status IN ('planned', 'in_progress')
		  AND po.product_id IN (%s)
		  AND po.planned_qty > po.actual_qty
		GROUP BY po.product_id, po.uom_id, po.id, po.order_number
	`, joinPlaceholders(placeholders), joinPlaceholders(placeholders))

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query incoming supplies: %w", err)
	}
	defer rows.Close()

	var supplies []domainMRP.MRPIncomingSupply
	for rows.Next() {
		var sup domainMRP.MRPIncomingSupply
		var expectedDate time.Time
		var sourceID uuid.UUID
		var sourceRef, sourceType string

		if err := rows.Scan(&sup.ProductID, &sup.UOMID, &sup.Quantity,
			&expectedDate, &sourceType, &sourceID, &sourceRef); err != nil {
			return nil, fmt.Errorf("scan incoming supply: %w", err)
		}

		sup.ID = uuid.New()
		sup.RunID = runID
		sup.ExpectedDate = expectedDate
		sup.SourceType = sourceType
		sup.SourceID = &sourceID
		sup.SourceRef = sourceRef

		supplies = append(supplies, sup)
	}

	return supplies, rows.Err()
}

// stockPosition — текущий остаток по продукту
type stockPosition struct {
	qtyAvailable float64
	qtyOnHand    float64
	qtyReserved  float64
}

func (s *MRPService) getStockPositions(
	ctx context.Context,
	db *sql.DB,
	productIDs []uuid.UUID,
) (map[uuid.UUID]stockPosition, error) {

	if len(productIDs) == 0 {
		return make(map[uuid.UUID]stockPosition), nil
	}

	placeholders := make([]string, len(productIDs))
	args := make([]any, len(productIDs))
	for i, pid := range productIDs {
		args[i] = pid
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}

	query := fmt.Sprintf(`
		SELECT
			product_id,
			COALESCE(SUM(qty_on_hand), 0) AS qty_on_hand,
			COALESCE(SUM(qty_reserved), 0) AS qty_reserved,
			COALESCE(SUM(qty_available), 0) AS qty_available
		FROM stock_balances
		WHERE product_id IN (%s)
		GROUP BY product_id
	`, joinPlaceholders(placeholders))

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query stock positions: %w", err)
	}
	defer rows.Close()

	stockMap := make(map[uuid.UUID]stockPosition)
	for rows.Next() {
		var pid uuid.UUID
		var pos stockPosition
		if err := rows.Scan(&pid, &pos.qtyOnHand, &pos.qtyReserved, &pos.qtyAvailable); err != nil {
			return nil, fmt.Errorf("scan stock position: %w", err)
		}
		stockMap[pid] = pos
	}

	return stockMap, rows.Err()
}

// ================================================================
// Phase 4: Генерация рекомендаций к закупке
// ================================================================

func (s *MRPService) generateRecommendations(
	ctx context.Context,
	db *sql.DB,
	runID uuid.UUID,
	netReqs []domainMRP.MRPRequirement,
) ([]domainMRP.MRPRecommendation, error) {

	// 1. Группируем net requirements по продукту
	type productDemand struct {
		totalNetQty    float64
		earliestNeed   time.Time
		requirementIDs []uuid.UUID
		uomID          uuid.UUID
	}

	demandByProduct := make(map[uuid.UUID]*productDemand)

	for _, req := range netReqs {
		if req.NetQty <= 0 {
			continue
		}

		d, ok := demandByProduct[req.ProductID]
		if !ok {
			d = &productDemand{
				uomID:        req.UOMID,
				earliestNeed: req.NeedByDate,
			}
			demandByProduct[req.ProductID] = d
		}

		d.totalNetQty += req.NetQty
		d.requirementIDs = append(d.requirementIDs, req.ID)
		if req.NeedByDate.Before(d.earliestNeed) {
			d.earliestNeed = req.NeedByDate
		}
	}

	// 2. Для каждого продукта с потребностью → создаём рекомендацию
	var recommendations []domainMRP.MRPRecommendation

	for productID, demand := range demandByProduct {
		// Получаем параметры MRP для продукта
		params, err := s.repo.GetProductParams(ctx, db, productID)
		if err != nil && err != sql.ErrNoRows {
			s.logger.Warn("failed to get mrp params",
				"product_id", productID, "error", err)
		}

		// Значения по умолчанию
		safetyStockQty := 0.0
		moq := 0.0
		orderMultiple := 1.0
		leadTimeDays := 0
		supplierID := (*uuid.UUID)(nil)
		isPreferred := false
		unitPrice := 0.0
		currency := "RUB"

		if params != nil {
			safetyStockQty = params.SafetyStockQty
			if params.MOQ != nil {
				moq = *params.MOQ
			}
			orderMultiple = params.OrderMultiple
			leadTimeDays = params.LeadTimeDays
			supplierID = params.DefaultSupplierID
		}

		// Если поставщик не задан в params → ищем preferred из supplier_products
		if supplierID == nil {
			supp, price, found := s.findPreferredSupplier(ctx, db, productID)
			if found {
				supplierID = supp
				unitPrice = price
				isPreferred = true
			}
		} else {
			// Получаем цену от указанного поставщика
			price, _ := s.getSupplierPrice(ctx, db, *supplierID, productID)
			unitPrice = price
			isPreferred = true
		}

		// Получаем lead time от поставщика (если не задан в params)
		if leadTimeDays == 0 && supplierID != nil {
			lt, _ := s.getSupplierLeadTime(ctx, db, *supplierID)
			leadTimeDays = lt
		}

		// 3. Расчёт количества к заказу
		totalToOrder := demand.totalNetQty + safetyStockQty

		// 4. Округление: MOQ + order_multiple
		roundedQty := totalToOrder
		if moq > 0 && roundedQty < moq {
			roundedQty = moq
		}
		if orderMultiple > 0 && orderMultiple != 1 {
			roundedQty = math.Ceil(roundedQty/orderMultiple) * orderMultiple
		}

		// 5. Расчёт дат
		latestOrderDate := demand.earliestNeed.AddDate(0, 0, -leadTimeDays)
		suggestedOrderDate := time.Now()
		if suggestedOrderDate.Before(latestOrderDate) {
			// Есть запас времени — заказываем не позже latest_order_date
			// Но рекомендуем делать заказ сейчас (для оптимизации)
		} else {
			// Уже опаздываем — заказ нужен срочно
			suggestedOrderDate = time.Now()
		}

		// 6. Стоимость
		totalCost := roundedQty * unitPrice

		rec := domainMRP.MRPRecommendation{
			ID:                 uuid.New(),
			RunID:              runID,
			ProductID:          productID,
			UOMID:              demand.uomID,
			SupplierID:         supplierID,
			IsPreferredSupplier: isPreferred,
			TotalNetQty:        demand.totalNetQty,
			SafetyStockQty:     safetyStockQty,
			TotalToOrder:       totalToOrder,
			MOQ:                &moq,
			OrderMultiple:      orderMultiple,
			RoundedOrderQty:    roundedQty,
			EarliestNeedDate:   demand.earliestNeed,
			LatestOrderDate:    latestOrderDate,
			SuggestedOrderDate: suggestedOrderDate,
			LeadTimeDays:       leadTimeDays,
			UnitPrice:          unitPrice,
			Currency:           currency,
			TotalCost:          totalCost,
			Status:             domainMRP.RecDraft,
			RequirementIDs:     demand.requirementIDs,
			Notes: fmt.Sprintf(
				"Net: %.3f, Safety: %.3f, MOQ: %.3f, Multiple: %.3f, Rounded: %.3f",
				demand.totalNetQty, safetyStockQty, moq, orderMultiple, roundedQty,
			),
		}

		recommendations = append(recommendations, rec)
	}

	return recommendations, nil
}

// ================================================================
// Вспомогательные методы для работы с поставщиками
// ================================================================

func (s *MRPService) findPreferredSupplier(
	ctx context.Context,
	db *sql.DB,
	productID uuid.UUID,
) (*uuid.UUID, float64, bool) {
	var supplierID uuid.UUID
	var unitPrice float64

	err := db.QueryRowContext(ctx, `
		SELECT supplier_id, unit_price
		FROM supplier_products
		WHERE product_id = $1
		  AND is_preferred = true
		  AND (price_valid_to IS NULL OR price_valid_to >= CURRENT_DATE)
		ORDER BY unit_price ASC
		LIMIT 1
	`, productID).Scan(&supplierID, &unitPrice)
	if err != nil {
		return nil, 0, false
	}
	return &supplierID, unitPrice, true
}

func (s *MRPService) getSupplierPrice(
	ctx context.Context,
	db *sql.DB,
	supplierID, productID uuid.UUID,
) (float64, error) {
	var price float64
	err := db.QueryRowContext(ctx, `
		SELECT unit_price
		FROM supplier_products
		WHERE supplier_id = $1 AND product_id = $2
		  AND (price_valid_to IS NULL OR price_valid_to >= CURRENT_DATE)
		ORDER BY price_valid_from DESC
		LIMIT 1
	`, supplierID, productID).Scan(&price)
	return price, err
}

func (s *MRPService) getSupplierLeadTime(
	ctx context.Context,
	db *sql.DB,
	supplierID uuid.UUID,
) (int, error) {
	var leadTime sql.NullInt64
	err := db.QueryRowContext(ctx,
		`SELECT lead_time_days FROM suppliers WHERE id = $1`, supplierID,
	).Scan(&leadTime)
	if err != nil || !leadTime.Valid {
		return 0, err
	}
	return int(leadTime.Int64), nil
}

// ================================================================
// Хелперы
// ================================================================

func generateRunNumber() string {
	return fmt.Sprintf("MRP-%s-%d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
}

func joinPlaceholders(p []string) string {
	result := ""
	for i, s := range p {
		if i > 0 {
			result += ", "
		}
		result += s
	}
	return result
}

func getUniqueProductIDs(reqs []grossRequirement) []uuid.UUID {
	seen := make(map[uuid.UUID]bool)
	var ids []uuid.UUID
	for _, r := range reqs {
		if !seen[r.ProductID] {
			seen[r.ProductID] = true
			ids = append(ids, r.ProductID)
		}
	}
	return ids
}

func groupIncomingByProduct(supplies []domainMRP.MRPIncomingSupply) map[uuid.UUID]float64 {
	m := make(map[uuid.UUID]float64)
	for _, s := range supplies {
		m[s.ProductID] += s.Quantity
	}
	return m
}

func countUniqueProducts(reqs []domainMRP.MRPRequirement) int {
	seen := make(map[uuid.UUID]bool)
	for _, r := range reqs {
		seen[r.ProductID] = true
	}
	return len(seen)
}

func sumTotalCost(recs []domainMRP.MRPRecommendation) float64 {
	var sum float64
	for _, r := range recs {
		sum += r.TotalCost
	}
	return sum
}