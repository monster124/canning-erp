package mrp

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
)

type RunFilter struct {
	Status *RunStatus
	Limit  int
	Offset int
}

type Repository interface {
	// --- Runs ---
	CreateRun(ctx context.Context, db dbtx.DBTX, run *MRPRun) error
	UpdateRunStatus(ctx context.Context, db dbtx.DBTX, runID uuid.UUID, status RunStatus, errMsg string, stats RunStats) error
	GetRunByID(ctx context.Context, db dbtx.DBTX, id uuid.UUID) (*MRPRun, error)
	GetLatestCompletedRun(ctx context.Context, db dbtx.DBTX) (*MRPRun, error)
	ListRuns(ctx context.Context, db dbtx.DBTX, limit, offset int) ([]*MRPRun, error)

	// --- Requirements ---
	BatchInsertRequirements(ctx context.Context, db dbtx.DBTX, reqs []MRPRequirement) error
	GetRequirementsByRun(ctx context.Context, db dbtx.DBTX, runID uuid.UUID) ([]*MRPRequirement, error)
	GetRequirementsByProduct(ctx context.Context, db dbtx.DBTX, runID, productID uuid.UUID) ([]*MRPRequirement, error)

	// --- Recommendations ---
	BatchInsertRecommendations(ctx context.Context, db dbtx.DBTX, recs []MRPRecommendation) error
	GetRecommendationsByRun(ctx context.Context, db dbtx.DBTX, runID uuid.UUID, status *RecommendationStatus) ([]*MRPRecommendation, error)
	UpdateRecommendationStatus(ctx context.Context, db dbtx.DBTX, recID uuid.UUID, status RecommendationStatus, approvedBy string) error

	// --- Incoming supplies ---
	BatchInsertIncomingSupplies(ctx context.Context, db dbtx.DBTX, supplies []MRPIncomingSupply) error

	// --- Product params ---
	GetProductParams(ctx context.Context, db dbtx.DBTX, productID uuid.UUID) (*MRPProductParams, error)
	UpsertProductParams(ctx context.Context, db dbtx.DBTX, params *MRPProductParams) error
	
	GetRequirementsPaged(ctx context.Context, db dbtx.DBTX, runID uuid.UUID, productID *uuid.UUID, limit, offset int) ([]*MRPRequirement, int, error)
	GetRecommendationsPaged(ctx context.Context, db dbtx.DBTX, runID uuid.UUID, status *RecommendationStatus, limit, offset int) ([]*MRPRecommendation, int, error)
}

type RunStats struct {
	OrdersProcessed         int
	ProductsCalculated      int
	RecommendationsGenerated int
	TotalValue              float64
	DurationMs              int64
}
