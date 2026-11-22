package production

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainProd "canning-erp/internal/domain/production"
	"github.com/google/uuid"
)

type OrderLifecycleUseCase struct {
	repo   domainProd.Repository
	logger *slog.Logger
	timeout time.Duration
}

func NewOrderLifecycleUseCase(repo domainProd.Repository, logger *slog.Logger) *OrderLifecycleUseCase {
	return &OrderLifecycleUseCase{
		repo:    repo,
		logger:  logger,
		timeout: 30 * time.Second,
	}
}

// ================================================================
// StartOrder — planned → in_progress
// ================================================================

func (uc *OrderLifecycleUseCase) StartOrder(
	ctx context.Context,
	db *sql.DB,
	orderID uuid.UUID,
	startedBy string,
) error {

	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокируем заказ (запрет параллельного start/cancel)
	order, err := uc.repo.GetOrderForUpdate(ctx, tx, orderID)
	if err != nil {
		return fmt.Errorf("lock order: %w", err)
	}

	// 2. State machine
	if err := domainProd.ValidateTransition(order.Status, domainProd.StatusInProgress); err != nil {
		return err
	}

	// 3. Обновление статуса + actual_start_date
	_, err = tx.ExecContext(ctx, `
		UPDATE production_orders
		SET status = 'in_progress',
		    actual_start_date = CURRENT_DATE,
		    updated_at = now(),
		    updated_by = $2
		WHERE id = $1
	`, orderID, startedBy)
	if err != nil {
		return fmt.Errorf("update order: %w", err)
	}

	// 4. Партия запуска → in_progress
	_, err = tx.ExecContext(ctx, `
		UPDATE production_batches
		SET status = 'in_progress', updated_at = now(), updated_by = $2
		WHERE order_id = $1 AND status = 'planned'
	`, orderID, startedBy)
	if err != nil {
		return fmt.Errorf("update batch: %w", err)
	}

	// 5. Событие
	if err := uc.repo.RecordEvent(ctx, tx, orderID,
		domainProd.StatusPlanned, domainProd.StatusInProgress,
		"start", startedBy, nil); err != nil {
		return fmt.Errorf("record event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("order started",
		"order_id", orderID,
		"order_number", order.OrderNumber,
		"started_by", startedBy,
	)
	return nil
}

// ================================================================
// CancelOrder — (draft|planned|in_progress|rejected) → cancelled
//
// Критично: снятие резервов сырья.
// Порядок в одной транзакции (Repeatable Read):
//   1. FOR UPDATE на заказ — запрет параллельного cancel/confirm
//   2. ValidateTransition
//   3. FOR UPDATE на партии с активными резервами
//   4. qty_reserved -= reserved (с CHECK >= 0 на уровне БД)
//   5. released_at на строки production_order_reservations
//   6. Статус заказа + событие
// ================================================================

func (uc *OrderLifecycleUseCase) CancelOrder(
	ctx context.Context,
	db *sql.DB,
	orderID uuid.UUID,
	cancelledBy string,
	reason string,
) error {

	ctx, cancel := context.WithTimeout(ctx, uc.timeout)
	defer cancel()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. Блокировка заказа
	order, err := uc.repo.GetOrderForUpdate(ctx, tx, orderID)
	if err != nil {
		return fmt.Errorf("lock order: %w", err)
	}

	// 2. State machine (cancelled достижим из всех не-терминальных)
	if err := domainProd.ValidateTransition(order.Status, domainProd.StatusCancelled); err != nil {
		return err
	}

	// 3. Активные резервы заказа
	reservations, err := uc.repo.GetReservationsForOrder(ctx, tx, orderID)
	if err != nil {
		return fmt.Errorf("get reservations: %w", err)
	}

	// 4. Снятие резервов
	//    FOR UPDATE на партии — защита от race со списанием FEFO
	//    (CompleteOperation тоже снимает резерв и списывает qty_available)
	for _, res := range reservations {
		if err := uc.repo.ReleaseReservation(ctx, tx, res.LotID, res.Quantity, cancelledBy); err != nil {
			return fmt.Errorf("release reservation lot %s: %w", res.LotID, err)
		}
	}

	// 5. Пометка строк резерва как снятых
	_, err = tx.ExecContext(ctx, `
		UPDATE production_order_reservations
		SET released_at = now(), released_by = $2
		WHERE order_id = $1 AND released_at IS NULL
	`, orderID, cancelledBy)
	if err != nil {
		return fmt.Errorf("mark reservations released: %w", err)
	}

	// 6. Статус заказа + событие
	if err := uc.repo.UpdateOrderStatusTx(ctx, tx, orderID,
		domainProd.StatusCancelled, cancelledBy); err != nil {
		return fmt.Errorf("update order status: %w", err)
	}

	if err := uc.repo.RecordEvent(ctx, tx, orderID,
		order.Status, domainProd.StatusCancelled,
		"cancel", cancelledBy, map[string]any{
			"reason":              reason,
			"reservations_released": len(reservations),
		}); err != nil {
		return fmt.Errorf("record event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("order cancelled",
		"order_id", orderID,
		"order_number", order.OrderNumber,
		"reservations_released", len(reservations),
		"reason", reason,
		"cancelled_by", cancelledBy,
	)
	return nil
}