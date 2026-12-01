package care

import "errors"

var (
	ErrInvalidOwner     = errors.New("invalid application owner")
	ErrInvalidProduct   = errors.New("invalid application product")
	ErrDuplicateProduct = errors.New("the same product is listed twice")
	ErrTooManyProducts  = errors.New("too many products in one application")
	ErrInvalidAppliedOn = errors.New("invalid application date")
	ErrInvalidMethod    = errors.New("invalid application method")
	ErrInvalidDose      = errors.New("invalid application dose")
	ErrInvalidNotes     = errors.New("invalid application notes")
	ErrInvalidSpecies   = errors.New("invalid application species")
	ErrNoTrees          = errors.New("no active trees for the application")
	ErrNotFound         = errors.New("application not found")
	ErrInvalidRepeat    = errors.New("invalid schedule repetition")
	ErrInvalidRepeatEnd = errors.New("invalid end of the schedule repetition")
	ErrReminderOutdated = errors.New("the reminder is for an occurrence that is no longer due")
	ErrInvalidNextOn    = errors.New("invalid schedule date")
	ErrScheduleNotFound = errors.New("schedule not found")
)
