package care

import "errors"

var (
	ErrInvalidOwner     = errors.New("invalid application owner")
	ErrInvalidProduct   = errors.New("invalid application product")
	ErrInvalidAppliedOn = errors.New("invalid application date")
	ErrInvalidMethod    = errors.New("invalid application method")
	ErrInvalidDose      = errors.New("invalid application dose")
	ErrInvalidNotes     = errors.New("invalid application notes")
	ErrInvalidSpecies   = errors.New("invalid application species")
	ErrNoTrees          = errors.New("no active trees for the application")
	ErrNotFound         = errors.New("application not found")
)
