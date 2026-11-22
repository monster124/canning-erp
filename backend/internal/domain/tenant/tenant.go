package tenant

import (
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusProvisioning Status = "provisioning"
	StatusActive       Status = "active"
	StatusSuspended    Status = "suspended"
)

type Tenant struct {
	ID           uuid.UUID
	Name         string
	Slug         string // уникальный код; БД = tenant_<slug>
	Code         string // если колонка code отдельно — можно = Slug
	Subdomain    string // часто = Slug
	DBName       string
	DSNEncrypted string
	Status       Status
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
