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
	CreateRun(ctx context.Context, db *sql.DB, run *MRPRun) error
	UpdateRunStatus(ctx context.Context, db *sql.DB, runID uuid.UUID, status RunStatus, errMsg string, stats RunStats) error
	GetRunByID(ctx context.Context, db *sql.DB, id uuid.UUID) (*MRPRun, error)
	GetLatestCompletedRun(ctx context.Context, db *sql.DB) (*MRPRun, error)
	ListRuns(ctx context.Context, db *sql.DB, limit, offset int) ([]*MRPRun, error)

	// --- Requirements ---
	BatchInsertRequirements(ctx context.Context, db *sql.DB, reqs []MRPRequirement) error
	GetRequirementsByRun(ctx context.Context, db *sql.DB, runID uuid.UUID) ([]*MRPRequirement, error)
	GetRequirementsByProduct(ctx context.Context, db *sql.DB, runID, productID uuid.UUID) ([]*MRPRequirement, error)

	// --- Recommendations ---
	BatchInsertRecommendations(ctx context.Context, db *sql.DB, recs []MRPRecommendation) error
	GetRecommendationsByRun(ctx context.Context, db *sql.DB, runID uuid.UUID, status *RecommendationStatus) ([]*MRPRecommendation, error)
	UpdateRecommendationStatus(ctx context.Context, db *sql.DB, recID uuid.UUID, status RecommendationStatus, approvedBy string) error

	// --- Incoming supplies ---
	BatchInsertIncomingSupplies(ctx context.Context, db *sql.DB, supplies []MRPIncomingSupply) error

	// --- Product params ---
	GetProductParams(ctx context.Context, db *sql.DB, productID uuid.UUID) (*MRPProductParams, error)
	UpsertProductParams(ctx context.Context, db *sql.DB, params *MRPProductParams) error
	
	GetRequirementsPaged(ctx context.Context, db *sql.DB, runID uuid.UUID, productID *uuid.UUID, limit, offset int) ([]*MRPRequirement, int, error)
	GetRecommendationsPaged(ctx context.Context, db *sql.DB, runID uuid.UUID, status *RecommendationStatus, limit, offset int) ([]*MRPRecommendation, int, error)
}

type RunStats struct {
	OrdersProcessed         int
	ProductsCalculated      int
	RecommendationsGenerated int
	TotalValue              float64
	DurationMs              int64
}
