package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
        "time"

	"canning-erp/internal/domain/production"
	"github.com/google/uuid"
)

// ProductionLifecycleRepo — реализация Order-lifecycle методов
type ProductionLifecycleRepo struct{}

func NewProductionLifecycleRepo() *ProductionLifecycleRepo {
	return &ProductionLifecycleRepo{}
}

func (r *ProductionLifecycleRepo) GetOrderForUpdate(
	ctx context.Context, tx *sql.Tx, id uuid.UUID,
) (*production.ProductionOrder, error) {

	var o production.ProductionOrder
	var plannedStart, plannedEnd, actualStart, actualEnd sql.NullTime
	var bomVer, custID, consDoc, rcptDoc sql.NullString
	var snapshot []byte

	err := tx.QueryRowContext(ctx, `
		SELECT id, order_number, order_date, planned_start_date, planned_end_date,
		       actual_start_date, actual_end_date, product_id, planned_qty,
		       actual_qty, scrap_qty, uom_id, bom_version_id, bom_snapshot,
		       status, priority, customer_id, customer_order_ref,
		       materials_consumed, consumption_doc_id, receipt_doc_id, notes,
		       created_at, updated_at, created_by, updated_by
		FROM production_orders WHERE id = $1 FOR UPDATE
	`, id).Scan(
		&o.ID, &o.OrderNumber, &o.OrderDate, &plannedStart, &plannedEnd,
		&actualStart, &actualEnd, &o.ProductID, &o.PlannedQty,
		&o.ActualQty, &o.ScrapQty, &o.UOMID, &bomVer, &snapshot,
		&o.Status, &o.Priority, &custID, &o.CustomerOrderRef,
		&o.MaterialsConsumed, &consDoc, &rcptDoc, &o.Notes,
		&o.CreatedAt, &o.UpdatedAt, &o.CreatedBy, &o.UpdatedBy,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, production.ErrOrderNotFound
		}
		return nil, fmt.Errorf("lock order: %w", err)
	}

	mapNullTime(&plannedStart, &o.PlannedStartDate)
	mapNullTime(&plannedEnd, &o.PlannedEndDate)
	mapNullTime(&actualStart, &o.ActualStartDate)
	mapNullTime(&actualEnd, &o.ActualEndDate)
	parseNullUUID(&bomVer, &o.BOMVersionID)
	parseNullUUID(&custID, &o.CustomerID)
	parseNullUUID(&consDoc, &o.ConsumptionDocID)
	parseNullUUID(&rcptDoc, &o.ReceiptDocID)

	return &o, nil
}

func (r *ProductionLifecycleRepo) UpdateOrderStatusTx(
	ctx context.Context, tx *sql.Tx, id uuid.UUID, status production.OrderStatus, updatedBy string,
) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE production_orders
		SET status = $2, updated_at = now(), updated_by = $3
		WHERE id = $1
	`, id, status, updatedBy)
	return err
}

func (r *ProductionLifecycleRepo) GetReservationsForOrder(
	ctx context.Context, tx *sql.Tx, orderID uuid.UUID,
) ([]production.ReservedMaterial, error) {

	rows, err := tx.QueryContext(ctx, `
		SELECT lot_id, product_id, quantity
		FROM production_order_reservations
		WHERE order_id = $1 AND released_at IS NULL
		ORDER BY created_at
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("query reservations: %w", err)
	}
	defer rows.Close()

	var res []production.ReservedMaterial
	for rows.Next() {
		var rm production.ReservedMaterial
		if err := rows.Scan(&rm.LotID, &rm.ProductID, &rm.Quantity); err != nil {
			return nil, err
		}
		res = append(res, rm)
	}
	return res, rows.Err()
}

// ReleaseReservation — атомарное уменьшение qty_reserved.
//
// RETURNING qty_reserved > 0: если после вычитания остаток стал < 0,
// CHECK-констрейнт chk_lot_qty (qty_reserved >= 0, миграция 0003)
// отклонит UPDATE. Мы дополнительно возвращаем флаг для диагностики.
// ВАЖНО: строка блокируется этим UPDATE до конца транзакции —
// параллельный CancelOrder/CompleteOperation встанет в очередь.
func (r *ProductionLifecycleRepo) ReleaseReservation(
	ctx context.Context, tx *sql.Tx, lotID uuid.UUID, qty float64, updatedBy string,
) error {

	res, err := tx.ExecContext(ctx, `
		UPDATE stock_lots
		SET qty_reserved = qty_reserved - $2,
		    updated_at = now(),
		    updated_by = $3
		WHERE id = $1
		  AND qty_reserved >= $2
	`, lotID, qty, updatedBy)
	if err != nil {
		return fmt.Errorf("release reservation: %w", err)
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		// Либо партия не существует, либо резерва недостаточно
		return fmt.Errorf(
			"%w: lot %s, tried to release %.3f",
			production.ErrReservationInsufficient, lotID, qty,
		)
	}
	return nil
}

// Helpers
func mapNullTime(n *sql.NullTime, target **time.Time) {
	if n.Valid {
		*target = &n.Time
	}
}

func parseNullUUID(n *sql.NullString, target **uuid.UUID) {
	if n.Valid {
		if id, err := uuid.Parse(n.String); err == nil {
			*target = &id
		}
	}
}
