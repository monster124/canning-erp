package bom

import "errors"

var (
	ErrHeaderNotFound      = errors.New("bom header not found")
	ErrVersionNotFound     = errors.New("bom version not found")
	ErrLineNotFound        = errors.New("bom line not found")
	ErrProductNotFound     = errors.New("product not found")
	ErrHeaderAlreadyExists = errors.New("bom for product already exists")
	ErrVersionNotDraft     = errors.New("bom version is not draft, cannot modify")
	ErrVersionNotApproved  = errors.New("bom version is not approved")
	ErrNoLines             = errors.New("bom version has no lines, cannot approve")
	ErrComponentNotFound   = errors.New("component product not found")
	ErrComponentInactive   = errors.New("component product is not active")
	ErrComponentRequired   = errors.New("component product is required")
	ErrComponentIsSelf     = errors.New("bom cannot reference its own product")
	ErrCircularReference   = errors.New("circular bom reference detected")
	ErrDuplicateComponent  = errors.New("duplicate component in bom version")
	ErrInvalidQuantity     = errors.New("quantity must be positive")
	ErrInvalidScrapFactor  = errors.New("scrap factor must be between 1.0 and 10.0")
	ErrInvalidPeriod       = errors.New("valid_to must be after valid_from")
	ErrProductTypeNoBOM    = errors.New("bom is only allowed for semi_finished or finished_good products")
	ErrUOMNotFound         = errors.New("uom not found")
)