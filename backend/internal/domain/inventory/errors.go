package inventory

import "errors"

var (
	ErrDocNotFound          = errors.New("document not found")
	ErrDocAlreadyConfirmed  = errors.New("document already confirmed")
	ErrDocAlreadyCancelled  = errors.New("document already cancelled")
	ErrLotNotFound          = errors.New("lot not found")
	ErrLotBlocked           = errors.New("lot blocked")
	ErrInsufficientStock    = errors.New("insufficient stock")
	ErrInvalidQuantity      = errors.New("invalid quantity")
	ErrTransferSameLocation = errors.New("transfer same location")
	ErrFEFOInsufficientStock = errors.New("fefo insufficient stock")
	ErrFEFOAllLotsExpired   = errors.New("fefo all lots expired")
	ErrFEFOAllLotsBlocked   = errors.New("fefo all lots blocked")
	ErrFEFOLotExpired       = errors.New("fefo lot expired")
	ErrFEFOLotBlocked       = errors.New("fefo lot blocked")
	ErrFEFOLotInsufficient  = errors.New("fefo lot insufficient")
	ErrFEFOLotNotFound      = errors.New("fefo lot not found")
)
