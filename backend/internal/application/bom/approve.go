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

type ApproveUseCase struct {
	repo   domainBOM.Repository
	logger *slog.Logger
}

func NewApproveUseCase(repo domainBOM.Repository, logger *slog.Logger) *ApproveUseCase {
	return &ApproveUseCase{repo: repo, logger: logger}
}

// Execute — утверждение версии (draft → approved) с SCD Type 2.
//
// Атомарно в одной транзакции (Repeatable Read):
//   1. Блокировка версии FOR UPDATE (запрет параллельного approval)
//   2. Валидация: статус draft, линии > 0, компоненты активны,
//      нет дублей, нет циклических ссылок
//   3. Архивация текущей approved-версии (valid_to = now)
//   4. Утверждение новой (valid_from = now, valid_to = NULL)
//
// Порядок 3→4 гарантирует: триггер fn_bom_version_validate_approved
// и partial unique index uk_bom_versions_one_approved не конфликтуют.
func (uc *ApproveUseCase) Execute(
	ctx context.Context,
	db *sql.DB,
	versionID uuid.UUID,
	approvedBy string,
) error {

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback() // no-op при успешном Commit

	// 1. Блокировка версии
	version, err := uc.repo.GetVersionByIDForUpdate(ctx, tx, versionID)
	if err != nil {
		return fmt.Errorf("lock version: %w", err)
	}
	if version.Status != domainBOM.StatusDraft {
		return fmt.Errorf("%w: status=%s", domainBOM.ErrVersionNotDraft, version.Status)
	}

	// 2. Валидация
	lines, err := uc.repo.GetLinesByVersion(ctx, tx, versionID)
	if err != nil {
		return fmt.Errorf("get lines: %w", err)
	}
	if len(lines) == 0 {
		return domainBOM.ErrNoLines
	}

	for _, l := range lines {
		info, err := uc.repo.GetProductInfo(ctx, tx, l.ComponentProductID)
		if err != nil {
			if err == domainBOM.ErrProductNotFound {
				return fmt.Errorf("%w: component %s", domainBOM.ErrComponentNotFound, l.ComponentProductID)
			}
			return fmt.Errorf("get component info: %w", err)
		}
		if info.Status != "active" {
			return fmt.Errorf("%w: component %s status=%s",
				domainBOM.ErrComponentInactive, l.ComponentProductID, info.Status)
		}
	}
	
	

	plain := make([]domainBOM.Line, 0, len(lines))
	for _, l := range lines {
		if l != nil {
			plain = append(plain, *l)
		}
	}
	if err := domainBOM.FindDuplicateLines(plain); err != nil {

	header, err := uc.repo.GetHeaderByID(ctx, tx, version.HeaderID)
	if err != nil {
		return fmt.Errorf("get header: %w", err)
	}

	cycle, err := uc.repo.WouldVersionCreateCycle(ctx, tx, versionID, header.ProductID)
	if err != nil {
		return fmt.Errorf("cycle check: %w", err)
	}
	if cycle {
		return domainBOM.ErrCircularReference
	}

	// 3. SCD Type 2: закрыть период текущей approved-версии
	archived, err := uc.repo.ArchiveCurrentApprovedTx(ctx, tx, header.ID, approvedBy)
	if err != nil {
		return fmt.Errorf("archive current approved: %w", err)
	}

	// 4. Утвердить новую версию
	if err := uc.repo.ApproveVersionTx(ctx, tx, versionID, approvedBy); err != nil {
		return fmt.Errorf("approve version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("bom version approved",
		"version_id", versionID,
		"header_id", header.ID,
		"version_no", version.VersionNo,
		"lines", len(lines),
		"superseded_versions", archived,
		"approved_by", approvedBy,
	)

	return nil
}

// Archive — ручная архивация approved-версии (без замены)
func (uc *ApproveUseCase) Archive(
	ctx context.Context,
	db *sql.DB,
	versionID uuid.UUID,
	archivedBy string,
) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Блокируем и проверяем статус
	version, err := uc.repo.GetVersionByIDForUpdate(ctx, tx, versionID)
	if err != nil {
		return fmt.Errorf("lock version: %w", err)
	}
	if version.Status != domainBOM.StatusApproved {
		return fmt.Errorf("%w: status=%s", domainBOM.ErrVersionNotApproved, version.Status)
	}

	if err := uc.repo.ArchiveVersionTx(ctx, tx, versionID, archivedBy); err != nil {
		return fmt.Errorf("archive version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	uc.logger.Info("bom version archived",
		"version_id", versionID,
		"archived_by", archivedBy,
	)
	return nil
}
