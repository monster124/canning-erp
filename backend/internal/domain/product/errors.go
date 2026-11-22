package product

import "errors"

var (
	ErrInvalidSKU        = errors.New("invalid sku")
	ErrEmptyName         = errors.New("product name is empty")
	ErrEmptyType         = errors.New("product type is empty")
	ErrShelfLifeRequired = errors.New("shelf life is required for this product type")
	ErrNotFound          = errors.New("product not found")
	ErrDuplicateSKU = errors.New("duplicate sku")
)
