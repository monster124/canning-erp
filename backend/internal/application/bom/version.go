package bom

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	domainBOM "canning-erp/internal/domain/bom"
	"github.com/google/uuid"
)

type VersionUseCase struct {
	repo   domainBOM.Repository
	logger *slog.Logger
}

func NewVersionUseCase(repo domainBOM.Repository, logger *slog.Logger) *VersionUseCase {
	return &VersionUseCase{repo: repo, logger: logger}
}

// CreateDraft — создаёт новую draft-версию (следующий номер).
// Опционально клонирует строки из существующей версии (итерация рецептуры).
func (uc *VersionUseCase) CreateDraft(
	ctx context.Context,
	db *sql.DB,
	input domainBOM.CreateVersionInput,
	createdBy string,
) (*domainBOM.Version, error) {

	// 1. Header существует
	header, err := uc.repo.GetHeaderByID(ctx, db, input.HeaderID)
	if err != nil {
		return nil, fmt.Errorf("get header: %w", err)
	}

	// 2. Следующий номер версии
	nextNo, err := uc.repo.NextVersionNo(ctx, db, input.HeaderID)
	if err != nil {
		return nil, fmt.Errorf("next version no: %w", err)
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	version := &domainBOM.Version{
		ID:        uuid.New(),
		HeaderID:  header.ID,
		VersionNo: nextNo,
		Status:    domainBOM.StatusDraft,
		Notes:     input.Notes,
		CreatedBy: createdBy,
		UpdatedBy: createdBy,
	}
	if err := uc.repo.CreateVersion(ctx, tx, version); err != nil {
		return nil, fmt.Errorf("create version: %w", err)
	}

	// 3. Клонирование строк (если указан источник)
	if input.CopyFromVersionID != nil {
		source, err := uc.repo.GetVersionByID(ctx, tx, *input.CopyFromVersionID)
		if err != nil {
			return nil, fmt.Errorf("get source version: %w", err)
		}
		if source.HeaderID != header.ID {
			return nil, fmt.Errorf("source version belongs to another bom header")
		}

		copied, err := uc.repo.CopyLines(ctx, tx, source.ID, version.ID, createdBy)
		if err != nil {
			return nil, fmt.Errorf("copy lines: %w", err)
		}
		uc.logger.Info("bom lines copied",
			"from_version", source.ID,
			"to_version", version.ID,
			"lines", copied,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("bom draft version created",
		"version_id", version.ID,
		"header_id", header.ID,
		"version_no", nextNo,
		"created_by", createdBy,
	)

	return version, nil
}