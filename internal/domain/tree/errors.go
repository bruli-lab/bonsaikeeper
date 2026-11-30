package tree

import "errors"

var (
	ErrInvalidName       = errors.New("invalid tree name")
	ErrInvalidSpecies    = errors.New("invalid tree species")
	ErrInvalidAcquiredOn = errors.New("invalid tree acquisition date")
	ErrInvalidSource     = errors.New("invalid tree source")
	ErrInvalidStatus     = errors.New("invalid tree status")
	ErrInvalidNotes      = errors.New("invalid tree notes")
	ErrInvalidOwner      = errors.New("invalid tree owner")
	ErrNotFound          = errors.New("tree not found")
)
