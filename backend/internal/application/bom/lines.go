package bom

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	domainBOM "canning-erp/internal/domain/bom"
	"github.com/google/uuid"
)

type LineUseCase struct {
	repo   domainBOM.Repository
	logger *slog.Logger
}

func NewLineUseCase(repo domainBOM.Repository, logger *slog.Logger) *LineUseCase {
	return &LineUseCase{repo: repo, logger: logger}
}

// AddLine — добавление компонента в DRAFT-версию
func (uc *LineUseCase) AddLine(
	ctx context.Context,
	db *sql.DB,
	versionID uuid.UUID,
	input domainBOM.LineInput,
	createdBy string,
) (*domainBOM.Line, error) {

	// 1. Версия существует и является draft
	version, err := uc.repo.GetVersionByID(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}
	if version.Status != domainBOM.StatusDraft {
		return nil, fmt.Errorf("%w: status=%s", domainBOM.ErrVersionNotDraft, version.Status)
	}

	// 2. Header → продукт
	header, err := uc.repo.GetHeaderByID(ctx, db, version.HeaderID)
	if err != nil {
		return nil, fmt.Errorf("get header: %w", err)
	}

	// 3. Доменная валидация (чистая логика — покрыта unit-тестами)
	if err := domainBOM.ValidateLineInput(header.ProductID, input); err != nil {
		return nil, err
	}

	// 4. Компонент существует и активен
	compInfo, err := uc.repo.GetProductInfo(ctx, db, input.ComponentProductID)
	if err != nil {
		if err == domainBOM.ErrProductNotFound {
			return nil, domainBOM.ErrComponentNotFound
		}
		return nil, fmt.Errorf("get component: %w", err)
	}
	if compInfo.Status != "active" {
		return nil, fmt.Errorf("%w: component %s status=%s",
			domainBOM.ErrComponentInactive, input.ComponentProductID, compInfo.Status)
	}

	// 5. UoM существует
	uomOK, err := uc.repo.UOMExists(ctx, db, input.UOMID)
	if err != nil {
		return nil, fmt.Errorf("check uom: %w", err)
	}
	if !uomOK {
		return nil, domainBOM.ErrUOMNotFound
	}

	// 6. Дубликат (component + operation) — friendly-ошибка;
	//    unique index uk_bom_line_component_op — страховка
	existing, err := uc.repo.GetLinesByVersion(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get existing lines: %w", err)
	}
	for _, l := range existing {
		if l.ComponentProductID == input.ComponentProductID && opEqual(l.OperationType, input.OperationType) {
			return nil, domainBOM.ErrDuplicateComponent
		}
	}

	// 7. Проверка циклов (approved-цепочка)
	cycle, err := uc.repo.WouldCreateCycle(ctx, db, header.ProductID, input.ComponentProductID)
	if err != nil {
		return nil, fmt.Errorf("cycle check: %w", err)
	}
	if cycle {
		return nil, domainBOM.ErrCircularReference
	}

	// 8. Вставка
	line := &domainBOM.Line{
		ID:                 uuid.New(),
		VersionID:          versionID,
		ComponentProductID: input.ComponentProductID,
		Quantity:           input.Quantity,
		UOMID:              input.UOMID,
		ScrapFactor:        domainBOM.ScrapOrDefault(input.ScrapFactor),
		OperationType:      input.OperationType,
		Notes:              input.Notes,
		CreatedBy:          createdBy,
		UpdatedBy:          createdBy,
	}
	if err := uc.repo.AddLine(ctx, db, line); err != nil {
		return nil, fmt.Errorf("add line: %w", err)
	}

	uc.logger.Info("bom line added",
		"version_id", versionID,
		"component", input.ComponentProductID,
		"quantity", input.Quantity,
		"created_by", createdBy,
	)

	return line, nil
}

// UpdateLine — изменение компонента в DRAFT-версии
func (uc *LineUseCase) UpdateLine(
	ctx context.Context,
	db *sql.DB,
	versionID, lineID uuid.UUID,
	input domainBOM.LineInput,
	updatedBy string,
) (*domainBOM.Line, error) {

	version, err := uc.repo.GetVersionByID(ctx, db, versionID)
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}
	if version.Status != domainBOM.StatusDraft {
		return nil, fmt.Errorf("%w: status=%s", domainBOM.ErrVersionNotDraft, version.Status)
	}

	line, err := uc.repo.GetLineByID(ctx, db, lineID)
	if err != nil {
		return nil, fmt.Errorf("get line: %w", err)
	}
	if line.VersionID != versionID {
		return nil, domainBOM.ErrLineNotFound
	}

	header, err := uc.repo.GetHeaderByID(ctx, db, version.HeaderID)
	if err != nil {
		return nil, fmt.Errorf("get header: %w", err)
	}

	if err := domainBOM.ValidateLineInput(header.ProductID, input); err != nil {
		return nil, err
	}

	// При смене компонента — повторные проверки существования и циклов
	if input.ComponentProductID != line.ComponentProductID {
		compInfo, err := uc.repo.GetProductInfo(ctx, db, input.ComponentProductID)
		if err != nil {
			if err == domainBOM.ErrProductNotFound {
				return nil, domainBOM.ErrComponentNotFound
			}
			return nil, err
		}
		if compInfo.Status != "active" {
			return nil, domainBOM.ErrComponentInactive
		}

		cycle, err := uc.repo.WouldCreateCycle(ctx, db, header.ProductID, input.ComponentProductID)
		if err != nil {
			return nil, err
		}
		if cycle {
			return nil, domainBOM.ErrCircularReference
		}
	}

	uomOK, err := uc.repo.UOMExists(ctx, db, input.UOMID)
	if err != nil || !uomOK {
		return nil, domainBOM.ErrUOMNotFound
	}

	line.ComponentProductID = input.ComponentProductID
	line.Quantity = input.Quantity
	line.UOMID = input.UOMID
	line.ScrapFactor = domainBOM.ScrapOrDefault(input.ScrapFactor)
	line.OperationType = input.OperationType
	line.Notes = input.Notes
	line.UpdatedBy = updatedBy

	if err := uc.repo.UpdateLine(ctx, db, line); err != nil {
		return nil, fmt.Errorf("update line: %w", err)
	}
	return line, nil
}

// RemoveLine — удаление компонента из DRAFT-версии
func (uc *LineUseCase) RemoveLine(
	ctx context.Context,
	db *sql.DB,
	versionID, lineID uuid.UUID,
) error {
	version, err := uc.repo.GetVersionByID(ctx, db, versionID)
	if err != nil {
		return fmt.Errorf("get version: %w", err)
	}
	if version.Status != domainBOM.StatusDraft {
		return fmt.Errorf("%w: status=%s", domainBOM.ErrVersionNotDraft, version.Status)
	}

	line, err := uc.repo.GetLineByID(ctx, db, lineID)
	if err != nil {
		return fmt.Errorf("get line: %w", err)
	}
	if line.VersionID != versionID {
		return domainBOM.ErrLineNotFound
	}

	return uc.repo.RemoveLine(ctx, db, lineID)
}

func opEqual(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}