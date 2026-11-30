package species

import "errors"

var (
	ErrInvalidScientificName = errors.New("invalid species scientific name")
	ErrInvalidName           = errors.New("invalid species name")
	ErrInvalidFamily         = errors.New("invalid species family")
	ErrInvalidGroup          = errors.New("invalid species group")
	ErrInvalidFoliage        = errors.New("invalid species foliage")
	ErrScientificNameInUse   = errors.New("species scientific name already in use")
	ErrInUse                 = errors.New("species in use")
	ErrNotFound              = errors.New("species not found")
)
