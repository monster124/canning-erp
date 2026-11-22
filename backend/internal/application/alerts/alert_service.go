// internal/application/alerts/alert_service.go
package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"canning-erp/internal/domain/inventory"
	"canning-erp/internal/domain/production"
	"canning-erp/internal/infrastructure/realtime"
	"github.com/google/uuid"
)

// AlertService — сервис алертов, слушает события и транслирует в SSE
type AlertService struct {
	sseHub  *realtime.SSEHub
	logger  *slog.Logger
}

func NewAlertService(sseHub *realtime.SSEHub, logger *slog.Logger) *AlertService {
	return &AlertService{sseHub: sseHub, logger: logger}
}

// OnFEFOWarning — вызывается при FEFO-предупреждениях (near-expiry, expired)
func (s *AlertService) OnFEFOWarning(tenantID uuid.UUID, warnings []inventory.FEFOWarning) {
	for _, w := range warnings {
		event := realtime.SSEEvent{
			Type: "expiry_alert",
			Payload: map[string]any{
				"lot_number":   w.LotNumber,
				"lot_id":       w.LotID,
				"warning_type": w.Type,
				"message":      w.Message,
				"expiry_date":  w.ExpiryDate,
				"severity":     mapWarningSeverity(w.Type),
			},
		}
		s.sseHub.BroadcastToTenant(tenantID, event)
	}
}

// OnProductionOrderCreated — уведомление о новом производственном заказе
func (s *AlertService) OnProductionOrderCreated(tenantID uuid.UUID, order *production.ProductionOrder) {
	s.sseHub.BroadcastToTenant(tenantID, realtime.SSEEvent{
		Type: "order_created",
		Payload: map[string]any{
			"order_id":     order.ID,
			"order_number": order.OrderNumber,
			"product_id":   order.ProductID,
			"planned_qty":  order.PlannedQty,
			"priority":     order.Priority,
		},
	})
}

// OnQCFail — алерт о провале контроля качества
func (s *AlertService) OnQCFail(tenantID uuid.UUID, orderID uuid.UUID, checkName string) {
	s.sseHub.BroadcastToTenant(tenantID, realtime.SSEEvent{
		Type: "qc_failed",
		Payload: map[string]any{
			"order_id":   orderID,
			"check_name": checkName,
			"timestamp":  time.Now(),
		},
	})
}

// OnMRPCompleted — уведомление о завершении MRP-прогона
func (s *AlertService) OnMRPCompleted(tenantID uuid.UUID, runID uuid.UUID, recommendations int, totalValue float64) {
	s.sseHub.BroadcastToTenant(tenantID, realtime.SSEEvent{
		Type: "mrp_completed",
		Payload: map[string]any{
			"run_id":          runID,
			"recommendations": recommendations,
			"total_value":     totalValue,
		},
	})
}

func mapWarningSeverity(wType string) string {
	switch wType {
	case "skipped_expired":
		return "critical"
	case "near_expiry":
		return "warning"
	case "skipped_quarantine":
		return "info"
	default:
		return "info"
	}
}