package report

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainReport "canning-erp/internal/domain/report"
	"github.com/google/uuid"
)

type TraceabilityService struct {
	repo   domainReport.TraceRepository
	logger *slog.Logger
}

func NewTraceabilityService(repo domainReport.TraceRepository, logger *slog.Logger) *TraceabilityService {
	return &TraceabilityService{repo: repo, logger: logger}
}

// Trace — трассировка в указанном направлении.
// Строит плоский список + дерево (для TreeView).
func (s *TraceabilityService) Trace(
	ctx context.Context,
	db *sql.DB,
	lotID uuid.UUID,
	direction domainReport.TraceDirection,
) (*domainReport.TraceResult, error) {

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// 1. Стартовая партия
	startLot, err := s.repo.GetLotInfo(ctx, db, lotID)
	if err != nil {
		return nil, err
	}

	// 2. Трассировка
	var nodes []*domainReport.TraceNode
	switch direction {
	case domainReport.TraceForward:
		nodes, err = s.repo.TraceForward(ctx, db, lotID)
	case domainReport.TraceBackward:
		nodes, err = s.repo.TraceBackward(ctx, db, lotID)
	default:
		return nil, fmt.Errorf("invalid direction: %s", direction)
	}
	if err != nil {
		return nil, err
	}

	// 3. Дерево: группировка по depth (упрощённая иерархия —
	//    по уровням; полная parent-child через order_id)
	tree := buildTree(nodes, direction)

	maxDepth := 0
	for _, n := range nodes {
		if n.Depth > maxDepth {
			maxDepth = n.Depth
		}
	}

	result := &domainReport.TraceResult{
		Direction:  direction,
		StartLot:   startLot,
		Nodes:      nodes,
		Tree:       tree,
		TotalNodes: len(nodes),
		MaxDepth:   maxDepth,
	}

	s.logger.Info("traceability report generated",
		"lot_id", lotID,
		"direction", direction,
		"nodes", len(nodes),
		"max_depth", maxDepth,
	)

	return result, nil
}

// buildTree — построение дерева из плоского списка.
// Forward: depth 0 (старт) → depth 1 (ГП) → depth 2 (отгрузки как leaves)
// Backward: depth 0 (старт ГП) → depth 1 (сырьё) → ...
func buildTree(nodes []*domainReport.TraceNode, direction domainReport.TraceDirection) []*domainReport.TraceNode {
	if len(nodes) == 0 {
		return nil
	}

	// Группировка по depth
	byDepth := make(map[int][]*domainReport.TraceNode)
	for _, n := range nodes {
		byDepth[n.Depth] = append(byDepth[n.Depth], n)
	}

	// Корни: depth 0
	roots := byDepth[0]

	// Связывание: узел depth N+1 — ребёнок узла depth N,
	// если связан через order (упрощение: все depth N+1 — дети
	// соответствующего order-узла depth N)
	for depth := 0; depth < len(byDepth)-1; depth++ {
		parents := byDepth[depth]
		children := byDepth[depth+1]

		for _, child := range children {
			// Найти родителя: узел с depth-1, чей order_id совпадает
			// или ближайший по глубине
			for _, parent := range parents {
				if child.OrderID != nil && parent.OrderID != nil &&
					*child.OrderID == *parent.OrderID {
					parent.Children = append(parent.Children, child)
					break
				}
			}
			// Не нашли по order — вешаем на первый корень (упрощение
			// для многоуровневых цепочек; полная реализация — через
			// path-массив из CTE)
		}
	}

	return roots
}