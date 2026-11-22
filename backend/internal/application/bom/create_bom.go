package bom

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	domainBOM "canning-erp/internal/domain/bom"
	"github.com/google/uuid"
)

type CreateBOMUseCase struct {
	repo   domainBOM.Repository
	logger *slog.Logger
}

func NewCreateBOMUseCase(repo domainBOM.Repository, logger *slog.Logger) *CreateBOMUseCase {
	return &CreateBOMUseCase{repo: repo, logger: logger}
}

// Execute — создаёт header BOM + первую draft-версию (v1)
func (uc *CreateBOMUseCase) Execute(
	ctx context.Context,
	db *sql.DB,
	input domainBOM.CreateBOMInput,
	createdBy string,
) (*domainBOM.CreateBOMResult, error) {

	if input.ProductID == uuid.Nil {
		return nil, domainBOM.ErrProductNotFound
	}

	// 1. Продукт существует
	info, err := uc.repo.GetProductInfo(ctx, db, input.ProductID)
	if err != nil {
		return nil, fmt.Errorf("get product: %w", err)
	}

	// 2. BOM имеет смысл только для полуфабрикатов и готовой продукции
	if info.Type != "semi_finished" && info.Type != "finished_good" {
		return nil, fmt.Errorf("%w: product type=%s", domainBOM.ErrProductTypeNoBOM, info.Type)
	}

	// 3. Продукт активен
	if info.Status != "active" {
		return nil, fmt.Errorf("%w: product status=%s", domainBOM.ErrProductNotFound, info.Status)
	}

	// 4. BOM для продукта ещё не существует (дружелюбная ошибка
	//    вместо raw unique violation)
	if _, err := uc.repo.GetHeaderByProductID(ctx, db, input.ProductID); err == nil {
		return nil, domainBOM.ErrHeaderAlreadyExists
	} else if !isNotFound(err) {
		return nil, err
	}

	// 5. Создание header + draft v1 в одной транзакции
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	header := &domainBOM.Header{
		ID:        uuid.New(),
		ProductID: input.ProductID,
		CreatedBy: createdBy,
		UpdatedBy: createdBy,
	}
	if err := uc.repo.CreateHeader(ctx, tx, header); err != nil {
		return nil, fmt.Errorf("create header: %w", err)
	}

	version := &domainBOM.Version{
		ID:        uuid.New(),
		HeaderID:  header.ID,
		VersionNo: 1,
		Status:    domainBOM.StatusDraft,
		Notes:     input.Notes,
		CreatedBy: createdBy,
		UpdatedBy: createdBy,
	}
	if err := uc.repo.CreateVersion(ctx, tx, version); err != nil {
		return nil, fmt.Errorf("create version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("bom created",
		"header_id", header.ID,
		"product_id", input.ProductID,
		"version_id", version.ID,
		"created_by", createdBy,
	)

	return &domainBOM.CreateBOMResult{Header: header, Version: version}, nil
}

func isNotFound(err error) bool {
	return err == domainBOM.ErrHeaderNotFound || err == domainBOM.ErrVersionNotFound
}