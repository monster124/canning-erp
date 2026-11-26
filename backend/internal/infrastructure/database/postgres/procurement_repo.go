package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"canning-erp/internal/domain/procurement"
	"github.com/google/uuid"
)

type ProcurementRepository struct{}

func NewProcurementRepository() *ProcurementRepository { return &ProcurementRepository{} }

const poCol... [truncated]