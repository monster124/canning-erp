package bom

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	domainBOM "canning-erp/internal/domain/bom"
	"github.com/google/uuid"
)

// BOMVersionDTO / BOMLineDTO — типы из production-модуля (Prompt 7)
type BOMVersionDTO struct {
	VersionID uuid.UUID
	VersionNo int
	Lines     []BOMLineDTO
}

type BOMLineDTO struct {
	ProductID   uuid.UUID
	Quantity    float64
	UOMID       uuid.UUID
	ScrapFactor float64
}

// BOMServiceAdapter — адаптер QueryUseCase под порт production.BOMService.
// Замыкает интеграцию: PlanOrderUseCase теперь получает реальные данные.
type BOMServiceAdapter struct {
	queryUC *QueryUseCase
}

func NewBOMServiceAdapter(queryUC *QueryUseCase) *BOMServiceAdapter {
	return &BOMServiceAdapter{queryUC: queryUC}
}

func (a *BOMServiceAdapter) GetApprovedVersion(
	ctx context.Context, db *sql.DB, productID uuid.UUID,
) (*BOMVersionDTO, error) {

	vwl, err := a.queryUC.GetApprovedVersion(ctx, db, productID)
	if err != nil {
		return nil, err
	}

	dto := &BOMVersionDTO{
		VersionID: vwl.Version.ID,
		VersionNo: vwl.Version.VersionNo,
		Lines:     make([]BOMLineDTO, 0, len(vwl.Lines)),
	}
	for _, l := range vwl.Lines {
		dto.Lines = append(dto.Lines, BOMLineDTO{
			ProductID:   l.ComponentProductID,
			Quantity:    l.Quantity,
			UOMID:       l.UOMID,
			ScrapFactor: domainBOM.ScrapOrDefault(l.ScrapFactor),
		})
	}
	return dto, nil
}

// GetSnapshot — возвращает map[string]any для production_orders.bom_snapshot.
//
// JSON round-trip гарантирует структуру, идентичную парсингу
// production.getComponentsForOperation: числа → float64, lines → []any.
func (a *BOMServiceAdapter) GetSnapshot(
	ctx context.Context, db *sql.DB, versionID uuid.UUID,
) (map[string]any, error) {

	snap, err := a.queryUC.GetSnapshot(ctx, db, versionID)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(snap)
	if err != nil {
		return nil, fmt.Errorf("marshal snapshot: %w", err)
	}

	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("unmarshal snapshot: %w", err)
	}
	return m, nil
}