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

type ReceiveUseCase struct {
	repo   domainInv.Repository
	uomResolver domainUOM.Resolver // ← НОВОЕ
	logger *slog.Logger
}

func NewReceiveUseCase(repo domainInv.Repository, logger *slog.Logger) *ReceiveUseCase {
	return &ReceiveUseCase{repo: repo, logger: logger}
}

// CreateReceipt — создание черновика документа приёмки
func (uc *ReceiveUseCase) CreateReceipt(
	ctx context.Context,
	db *sql.DB,
	input domainInv.ReceiptInput,
	createdBy string,
) (*domainInv.ReceiptDocument, error) {
	// Валидация
	if len(input.Lines) == 0 {
		return nil, fmt.Errorf("receipt must have at least one line")
	}
	for i, line := range input.Lines {
		if line.Quantity <= 0 {
			return nil, fmt.Errorf("line %d: quantity must be positive", i+1)
		}
		if line.LotNumber == "" {
			return nil, fmt.Errorf("line %d: lot number is required", i+1)
		}
	}
	
	conv, err := uc.uomResolver.Converter(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("uom converter: %w", err)
	}

	// Прогреваем UoM для каждого продукта строки
	uomsCache := make(map[uuid.UUID]*domainUOM.ProductUOMs)

	for i, line := range input.Lines {
		if line.Quantity <= 0 {
			return nil, fmt.Errorf("line %d: quantity must be positive", i+1)
		}

		uoms, ok := uomsCache[line.ProductID]
		if !ok {
			uoms, err = uc.uomResolver.ProductUOMs(ctx, db, line.ProductID)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", i+1, err)
			}
			uomsCache[line.ProductID] = uoms
		}

		// ── НОВОЕ: если uom строки != inventory_uom продукта ──
		if line.UOMID != uoms.InventoryUOMID {
			converted, err := conv.Convert(line.Quantity, line.UOMID, uoms.InventoryUOMID)
			if err != nil {
				return nil, fmt.Errorf("line %d: uom conversion (%s → inventory): %w",
					i+1, "procurement", err)
			}
			// Подменяем на конвертированные значения — документ
			// хранит данные в inventory_uom (примечание ниже)
			input.Lines[i].Quantity = converted
			input.Lines[i].UOMID = uoms.InventoryUOMID
		}
	}

	doc := &domainInv.ReceiptDocument{
		ID:               uuid.New(),
		SupplierID:       input.SupplierID,
		WarehouseID:      input.WarehouseID,
		Status:           domainInv.DocDraft,
		SupplierDocNumber: input.SupplierDocNumber,
		SupplierDocDate:  input.SupplierDocDate,
		Notes:            input.Notes,
		DocDate:          time.Now(),
		CreatedBy:        createdBy,
		UpdatedBy:        createdBy,
	}

	var lines []domainInv.ReceiptLine
	for _, li := range input.Lines {
		lines = append(lines, domainInv.ReceiptLine{
			ProductID:      li.ProductID,
			Quantity:       li.Quantity,
			UOMID:          li.UOMID,
			LotNumber:      li.LotNumber,
			ProductionDate: li.ProductionDate,
			ExpiryDate:     li.ExpiryDate,
			LocationID:     li.LocationID,
			UnitCost:       li.UnitCost,
			Notes:          li.Notes,
		})
	}

	if err := uc.repo.CreateReceiptDoc(ctx, db, doc, lines); err != nil {
		return nil, fmt.Errorf("create receipt doc: %w", err)
	}

	uc.logger.Info("receipt created",
		"doc_id", doc.ID, "doc_number", doc.DocNumber,
		"lines", len(lines), "created_by", createdBy)

	return doc, nil
}

// ConfirmReceipt — подтверждение приёмки → создание партий и движений
func (uc *ReceiveUseCase) ConfirmReceipt(
	ctx context.Context,
	db *sql.DB,
	docID uuid.UUID,
	confirmedBy string,
) error {
	if err := uc.repo.ConfirmReceipt(ctx, db, docID, confirmedBy); err != nil {
		return fmt.Errorf("confirm receipt: %w", err)
	}

	uc.logger.Info("receipt confirmed", "doc_id", docID, "confirmed_by", confirmedBy)
	return nil
}