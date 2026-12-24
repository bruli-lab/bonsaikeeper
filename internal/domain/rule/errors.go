package rule

import "errors"

var (
	ErrNotFound        = errors.New("care rule not found")
	ErrInvalidOwner    = errors.New("invalid care rule owner")
	ErrInvalidTrigger  = errors.New("invalid care rule trigger")
	ErrInvalidTitle    = errors.New("invalid care rule title")
	ErrInvalidMonths   = errors.New("invalid care rule months")
	ErrNoSpecies       = errors.New("the care rule has no species")
	ErrInvalidReplaced = errors.New("a care rule can only replace a product it does not apply")
	ErrMissingNotes    = errors.New("a care rule without products needs notes")
)
