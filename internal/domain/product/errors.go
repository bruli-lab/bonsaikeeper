package product

import "errors"

var (
	ErrInvalidName        = errors.New("invalid product name")
	ErrInvalidBrand       = errors.New("invalid product brand")
	ErrInvalidType        = errors.New("invalid product type")
	ErrInvalidComposition = errors.New("invalid product composition")
	ErrInvalidDescription = errors.New("invalid product description")
	ErrInvalidDose        = errors.New("invalid product dose")
	ErrInvalidMethods     = errors.New("invalid product application methods")
	ErrInvalidRotation    = errors.New("invalid product rotation")
	ErrInvalidYearlyLimit = errors.New("invalid product yearly limit")
	ErrNameInUse          = errors.New("product name already in use")
	ErrInUse              = errors.New("product in use")
	ErrNotFound           = errors.New("product not found")
	ErrInvalidOwner       = errors.New("invalid product owner")
)
