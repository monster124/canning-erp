package tenant

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"canning-erp/internal/domain/tenant"
	pkgerr "canning-erp/pkg/errors"
)

// ConnectionInvalidator — порт пула (не тащить postgres в application).
type ConnectionInvalidator interface {
	Invalidate(ctx context.Context, tenantID uuid.UUID) error
}

type SuspendUseCase struct {
	repo        tenant.SuperAdminRepository
	invalidator ConnectionInvalidator
	logger      *slog.Logger
}

func NewSuspendUseCase(repo tenant.SuperAdminRepository, invalidator ConnectionInvalidator, logger *slog.Logger) *SuspendUseCase {
	return &SuspendUseCase{repo: repo, invalidator: invalidator, logger: logger}
}

func (uc *SuspendUseCase) Execute(ctx context.Context, tenantID uuid.UUID, reason, actorID string) error {
	if tenantID == uuid.Nil {
		return pkgerr.New("tenant id is required")
	}

	if err := uc.repo.Suspend(ctx, tenantID, reason); err != nil {
		if pkgerr.IsNotFound(err) {
			return tenant.ErrNotFound
		}
		return pkgerr.Wrap(err, "suspend tenant")
	}

	if uc.invalidator != nil {
		if err := uc.invalidator.Invalidate(ctx, tenantID); err != nil {
			uc.logger.Error("invalidate tenant pool after suspend",
				"tenant_id", tenantID, "error", err)
			return pkgerr.Wrap(err, "invalidate tenant connections")
		}
	}

	uc.logger.Info("tenant suspended",
		"tenant_id", tenantID, "reason", reason, "by", actorID)
	return nil
}
