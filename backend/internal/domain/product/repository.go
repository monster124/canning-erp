package product

import (
	"context"
	"github.com/google/uuid"
)

// Repository — порт репозитория продуктов (реализуется в infrastructure)
type Repository interface {
	Create(ctx context.Context, p *Product) error
	GetByID(ctx context.Context, id uuid.UUID) (*Product, error)
	GetBySKU(ctx context.Context, sku string) (*Product, error)
	GetByBarcode(ctx context.Context, barcode string) (*Product, error)  // Для мобильного склада
	List(ctx context.Context, filter Filter) ([]*Product, int, error)
	Update(ctx context.Context, p *Product) error
	UpdateStatus(ctx context.Context, id uuid.UUID, status Status, updatedBy string) error
}

type Filter struct {
	Type       *Type
	Status     *Status
	CategoryID *uuid.UUID
	Search     string    // Нечёткий поиск по name/sku/barcode
	Limit      int
	Offset     int
}
