package product

import (
	"context"
	"errors"
	"canning-erp/internal/domain/product"
)

type CreateUseCase struct {
	repo   product.Repository
	logger *slog.Logger
}

func NewCreateUseCase(repo product.Repository, logger *slog.Logger) *CreateUseCase {
	return &CreateUseCase{repo: repo, logger: logger}
}

func (uc *CreateUseCase) Execute(ctx context.Context, db *sql.DB, req product.CreateRequest, createdBy string) (*product.Product, error) {
	// 1. Валидация
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}

	// 2. Проверка уникальности SKU
	existing, err := uc.repo.GetBySKU(ctx, in.SKU)
	if err != nil && !errors.IsNotFound(err) {
		return nil, fmt.Errorf("check sku uniqueness: %w", err)
	}
	if existing != nil {
		return nil, product.ErrDuplicateSKU
	}

	// 3. Создание сущности
	p := &product.Product{
		ID:               uuid.New(),
		SKU:              req.SKU,
		Barcode:          req.Barcode,
		Name:             req.Name,
		Description:      req.Description,
		CategoryID:       req.CategoryID,
		Type:             req.Type,
		Status:           product.StatusDraft,
		BaseUOMID:        req.BaseUOMID,
		InventoryUOMID:   req.InventoryUOMID,
		ProcurementUOMID: req.ProcurementUOMID,
		ShelfLifeDays:    req.ShelfLifeDays,
		StorageTempClass: req.StorageTempClass,
		DefaultLocationID: req.DefaultLocationID,
		NetWeightKg:      req.NetWeightKg,
		GrossWeightKg:    req.GrossWeightKg,
		VolumeL:          req.VolumeL,
		Attributes:       req.Attributes,
		CreatedBy:        createdBy,
		UpdatedBy:        createdBy,
	}

	// 4. Сохранение
	if err = uc.repo.Create(ctx, p); err != nil {
		return nil, fmt.Errorf("create product: %w", err)
	}

	uc.logger.Info("product created",
		"product_id", p.ID,
		"sku", p.SKU,
		"type", p.Type,
		"created_by", createdBy,
	)

	return p, nil
}
