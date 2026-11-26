package postgres

import (
	"context"
	"database/sql"
	"fmt"

	domainReport "canning-erp/internal/domain/report"
	"github.com/google/uuid"
)

type TraceabilityRepository struct{}

func NewTraceabilityRepository() *TraceabilityRepository {
	return &TraceabilityRepository{}
}

// TraceF... [truncated]