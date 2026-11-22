package mrp

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ================================================================
// Value Objects
// ================================================================

type RunStatus string

const (
	RunRunning    RunStatus = "running"
	RunCompleted  RunStatus = "completed"
	RunFailed     RunStatus = "failed"
	RunSuperseded RunStatus = "superseded"
)

type RequirementType string

const (
	ReqGross RequirementType = "gross"
	ReqNet   RequirementType = "net"
)

type DemandSource string

const (
	DemandProductionOrder DemandSource = "production_order"
	DemandSafetyStock     DemandSource = "safety_stock"
	DemandManual          DemandSource = "manual"
)

type RecommendationStatus string

const (
	RecDraft        RecommendationStatus = "draft"
	RecApproved     RecommendationStatus = "approved"
	RecRejected     RecommendationStatus = "rejected"
	RecAutoApproved RecommendationStatus = "auto_approved"
)

type LotSizingStrategy string

const (
	StrategyLotForLot  LotSizingStrategy = "lot_for_lot"
	StrategyFixedOrder LotSizingStrategy = "fixed_order"
	StrategyPeriodOrder LotSizingStrategy = "period_order"
)

// ================================================================
// Entities
// ================================================================

type MRPRun struct {
	ID                   uuid.UUID
	RunNumber            string
	RunDate              time.Time
	PlanningHorizonDays  int
	PlannedFromDate      time.Time
	PlannedToDate        time.Time
	IncludeStatusList    []string
	DefaultSafetyStockDays int
	DefaultNearExpiryDays  int
	Status               RunStatus
	StartedAt            time.Time
	CompletedAt          *time.Time
	DurationMs           int64
	OrdersProcessed      int
	ProductsCalculated   int
	RecommendationsGenerated int
	TotalValue           float64
	ErrorMessage         string
	ParametersSnapshot   map[string]any
	CreatedAt            time.Time
	CreatedBy            string
}

type MRPRequirement struct {
	ID                uuid.UUID
	RunID             uuid.UUID
	ProductID         uuid.UUID
	UOMID             uuid.UUID
	BOMLevel          int
	ParentProductID   *uuid.UUID
	RequirementType   RequirementType
	GrossQty          float64
	OnHandQty         float64
	IncomingQty       float64
	ReservedQty       float64
	NetQty            float64
	NeedByDate        time.Time
	EarliestOrderDate *time.Time
	DemandSource      DemandSource
	SourceOrderID     *uuid.UUID
	SourceDetails     map[string]any
	CreatedAt         time.Time
}

type MRPRecommendation struct {
	ID                 uuid.UUID
	RunID              uuid.UUID
	ProductID          uuid.UUID
	UOMID              uuid.UUID
	SupplierID         *uuid.UUID
	IsPreferredSupplier bool
	TotalNetQty        float64
	SafetyStockQty     float64
	TotalToOrder       float64
	MOQ                *float64
	OrderMultiple      float64
	RoundedOrderQty    float64
	EarliestNeedDate   time.Time
	LatestOrderDate    time.Time
	SuggestedOrderDate time.Time
	LeadTimeDays       int
	UnitPrice          float64
	Currency           string
	TotalCost          float64
	Status             RecommendationStatus
	PurchaseOrderID    *uuid.UUID
	RequirementIDs     []uuid.UUID
	Notes              string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	ApprovedBy         string
	ApprovedAt         *time.Time
}

type MRPProductParams struct {
	ID                uuid.UUID
	ProductID         uuid.UUID
	SafetyStockQty    float64
	SafetyStockDays   *int
	ReorderPoint      *float64
	MOQ               *float64
	OrderMultiple     float64
	DefaultSupplierID *uuid.UUID
	LeadTimeDays      int
	LotSizingStrategy LotSizingStrategy
	FixedOrderQty     *float64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	CreatedBy         string
	UpdatedBy         string
}

type MRPIncomingSupply struct {
	ID          uuid.UUID
	RunID       uuid.UUID
	ProductID   uuid.UUID
	UOMID       uuid.UUID
	Quantity    float64
	ExpectedDate time.Time
	SourceType  string
	SourceID    *uuid.UUID
	SourceRef   string
	CreatedAt   time.Time
}

// ================================================================
// DTOs
// ================================================================

type RunRequest struct {
	PlanningHorizonDays int      `json:"planning_horizon_days"`
	IncludeStatusList   []string `json:"include_status_list"`
	PlannedFromDate     *time.Time `json:"planned_from_date"`
}

type RunResult struct {
	RunID              uuid.UUID
	RunNumber          string
	OrdersProcessed    int
	ProductsCalculated int
	Recommendations    int
	TotalValue         float64
	DurationMs         int64
}

// ================================================================
// Errors
// ================================================================

var (
	ErrRunNotFound          = errors.New("mrp run not found")
	ErrRunAlreadyCompleted  = errors.New("mrp run already completed")
	ErrNoOrdersToProcess    = errors.New("no production orders to process")
	ErrBOMNotApproved       = errors.New("bom version is not approved for product")
	ErrRecommendationNotFound = errors.New("mrp recommendation not found")
	ErrRecommendationAlreadyActioned = errors.New("recommendation already approved or rejected")
)