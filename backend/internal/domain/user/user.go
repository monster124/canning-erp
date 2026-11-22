package user

import (
	"time"
	"github.com/google/uuid"
)

type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
	StatusLocked   Status = "locked"
)

type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	FullName     string
	Locale       string
	Status       Status
	Roles        []string
	Permissions  []string
	FailedAttempts int
	LockedUntil  *time.Time
	CreatedBy    string
	UpdatedBy    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Phone              string
	MustChangePassword bool
	LastLoginAt        *time.Time
}
