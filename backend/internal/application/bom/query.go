package bom

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	domainBOM "canning-erp/internal/domain/bom"
	"github.com/google/uuid"
)

type QueryUseCase struct {
	repo   domainBOM.Repository
	logger *slog.Logger
}

func NewQueryUseCase(repo domainBOM.Repository, logger *slog.Logger) *QueryUseCase {
	return &QueryUseCase{repo: repo, logger: logger}
}

type BOMWithVersions struct {
	Header   *domainBOM.Header                  `json:"header"`
	Versions []domainBOM.VersionWithLineCount   `json:"versions"`
}

type VersionWithLines struct {
	Version *domainBOM.Version        `json:"version"`
	Lines   []domainBOM.LineWithProduct `json:"lines"`
}

// GetBOMByProduct — header + все версии (для экрана истории рецептур)
func (uc *QueryUseCase) GetBOMByProduct(
	ctx context.Context, db *sql.DB, productID uuid.UUID,
) (*BOMWithVersions, error) {

	header, err := uc.repo.GetHeaderByProductID(ctx, db, productID)
	if err != nil {
		return nil, fmt.Errorf("get header: %w", err)
	}

	versions, err := uc.repo.ListVersionsByHeader(ctx, db, header.ID)
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}

	result := &BOMWithVersions{
		Header:   header,
		Versions: make([]domainBOM.VersionWithLineCount, 0, len(versions)),
	}

	for _, v := range versions {
		lines, err := uc.repo.GetLinesByVersion(ctx, db, v.ID)
		if err != nil {
			return nil, fmt.Errorf("count lines: %w", err)
		}
		result.Versions = append(result.Versions, domainBOM.VersionWithLineCount{
			Version:   *v,
			LineCount: len(lines),
		})
	}

	return result, nil
}

// GetVersion — версия + строки с данными компонентов
func (uc *QueryUseCase) GetVersion(
	ctx context.Context, db *sql.DB, versionID uuid.UUID,
) (*VersionWithLines, error) {

	version, err := uc.repo.GetVersionByID(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}

	lines, err := uc.repo.GetLinesWithProductInfo(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get lines: %w", err)
	}

	return &VersionWithLines{Version: version, Lines: lines}, nil
}

// GetApprovedVersion — действующая версия продукта.
// Точка интеграции для production (PlanOrder).
func (uc *QueryUseCase) GetApprovedVersion(
	ctx context.Context, db *sql.DB, productID uuid.UUID,
) (*VersionWithLines, error) {

	version, err := uc.repo.GetApprovedVersionByProduct(ctx, db, productID)
	if err != nil {
		if err == domainBOM.ErrVersionNotFound {
			return nil, fmt.Errorf("%w: no approved bom for product %s",
				domainBOM.ErrVersionNotFound, productID)
		}
		return nil, fmt.Errorf("get approved version: %w", err)
	}

	lines, err := uc.repo.GetLinesWithProductInfo(ctx, db, version.ID)
	if err != nil {
		return nil, fmt.Errorf("get lines: %w", err)
	}

	return &VersionWithLines{Version: version, Lines: lines}, nil
}

// GetSnapshot — JSONB-снимок версии для production_orders.bom_snapshot.
//
// Структура жёстко зафиксирована контрактом production.getComponentsForOperation
// (см. домен Snapshot + тест TestSnapshotJSONCompatibility).
func (uc *QueryUseCase) GetSnapshot(
	ctx context.Context, db *sql.DB, versionID uuid.UUID,
) (*domainBOM.Snapshot, error) {

	version, err := uc.repo.GetVersionByID(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}

	header, err := uc.repo.GetHeaderByID(ctx, db, version.HeaderID)
	if err != nil {
		return nil, fmt.Errorf("get header: %w", err)
	}

	lines, err := uc.repo.GetLinesWithProductInfo(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get lines: %w", err)
	}

	snap := &domainBOM.Snapshot{
		VersionID: version.ID.String(),
		VersionNo: version.VersionNo,
		ProductID: header.ProductID.String(),
		Lines:     make([]domainBOM.SnapshotLine, 0, len(lines)),
	}
	if version.ApprovedAt != nil {
		snap.ApprovedAt = version.ApprovedAt.UTC().Format(time.RFC3339)
	}

	for _, l := range lines {
		opType := ""
		if l.OperationType != nil {
			opType = *l.OperationType
		}
		snap.Lines = append(snap.Lines, domainBOM.SnapshotLine{
			ProductID:     l.ComponentProductID.String(),
			ProductSKU:    l.ProductSKU,
			ProductName:   l.ProductName,
			Quantity:      l.Quantity,
			UOMID:         l.UOMID.String(),
			ScrapFactor:   domainBOM.ScrapOrDefault(l.ScrapFactor),
			OperationType: opType, // ВСЕГДА присутствует в JSON — контракт production
		})
	}

	return snap, nil
}