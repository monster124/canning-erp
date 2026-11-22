package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	domainInv "canning-erp/internal/domain/inventory"
	"github.com/google/uuid"
)

type CountUseCase struct {
	repo   domainInv.Repository
	logger *slog.Logger
}

// CreateCountSheet — создание инвентаризационной описи
// Автоматически заполняет qty_expected текущими остатками из stock_balances
func (uc *CountUseCase) CreateCountSheet(
	ctx context.Context,
	db *sql.DB,
	warehouseID uuid.UUID,
	locationID *uuid.UUID,
	productID *uuid.UUID,
	countType string,
	createdBy string,
) (*domainInv.CountSheet, error) {
	sheet := &domainInv.CountSheet{
		ID:          uuid.New(),
		WarehouseID: warehouseID,
		LocationID:  locationID,
		ProductID:   productID,
		CountType:   countType,
		Status:      domainInv.DocDraft,
		CreatedBy:   createdBy,
		UpdatedBy:   createdBy,
	}

	// Получаем текущие остатки для ожидаемых количеств
	balances, err := uc.repo.ListBalances(ctx, db, domainInv.BalanceFilter{
		WarehouseID: &warehouseID,
		LocationID:  locationID,
		ProductID:   productID,
	})
	if err != nil {
		return nil, fmt.Errorf("get balances for count: %w", err)
	}

	var lines []domainInv.CountLine
	for i, bal := range balances {
		lines = append(lines, domainInv.CountLine{
			ID:         uuid.New(),
			LineNo:     i + 1,
			ProductID:  bal.ProductID,
			LocationID: bal.LocationID,
			UOMID:      bal.UOMID,
			QtyExpected: bal.QtyOnHand,
			CreatedBy:  createdBy,
			UpdatedBy:  createdBy,
		})
	}

	if err := uc.repo.CreateCountSheet(ctx, db, sheet, lines); err != nil {
		return nil, fmt.Errorf("create count sheet: %w", err)
	}

	uc.logger.Info("count sheet created",
		"sheet_id", sheet.ID, "lines", len(lines), "created_by", createdBy)

	return sheet, nil
}

// UpdateCountLine — кладовщик вводит фактическое количество
func (uc *CountUseCase) UpdateCountLine(
	ctx context.Context,
	db *sql.DB,
	lineID uuid.UUID,
	qtyCounted float64,
	countedBy string,
) error {
	if qtyCounted < 0 {
		return domainInv.ErrInvalidQuantity
	}
	if err := uc.repo.UpdateCountLine(ctx, db, lineID, qtyCounted, countedBy); err != nil {
		return fmt.Errorf("update count line: %w", err)
	}
	return nil
}

// ConfirmCountSheet — подтверждение инвентаризации → корректирующие движения
func (uc *CountUseCase) ConfirmCountSheet(
	ctx context.Context,
	db *sql.DB,
	sheetID uuid.UUID,
	confirmedBy string,
) error {
	if err := uc.repo.ConfirmCountSheet(ctx, db, sheetID, confirmedBy); err != nil {
		return fmt.Errorf("confirm count sheet: %w", err)
	}

	uc.logger.Info("count sheet confirmed", "sheet_id", sheetID, "confirmed_by", confirmedBy)
	return nil
}