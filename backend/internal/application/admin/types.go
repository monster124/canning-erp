package admin

import (
	"time"

	"github.com/google/uuid"
)

type UserFilter struct {
	Search string
	Active *bool
	Limit  int
	Offset int
}

type Role struct {
	ID   uuid.UUID
	Code string
	Name string
}

type AuditFilter struct {
	UserID    *uuid.UUID
	EventType string
	DateFrom  *time.Time
	DateTo    *time.Time
	Limit     int
	Offset    int
}

type AuditEntry struct {
	ID             uuid.UUID
	UserID         *uuid.UUID
	EmailAttempted string
	EventType      string
	IPAddress      string
	UserAgent      string
	Details        []byte
	CreatedAt      time.Time
}
