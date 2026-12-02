package care

import "errors"

var (
	ErrInvalidOwner     = errors.New("invalid application owner")
	ErrInvalidProduct   = errors.New("invalid application product")
	ErrDuplicateProduct = errors.New("the same product is listed twice")
	ErrTooManyProducts  = errors.New("too many products in one application")
	ErrInvalidRate      = errors.New("the dose is not a single amount per litre")
	ErrInvalidDosing    = errors.New("invalid water or pump volume of the automated watering")
	ErrTooConcentrated  = errors.New("the products need more mix than the pump draws")
	ErrInvalidAppliedOn = errors.New("invalid application date")
	ErrInvalidMethod    = errors.New("invalid application method")
	ErrInvalidDose      = errors.New("invalid application dose")
	ErrInvalidNotes     = errors.New("invalid application notes")
	ErrInvalidSpecies   = errors.New("invalid application species")
	ErrNoTrees          = errors.New("no active trees for the application")
	ErrInvalidTrees     = errors.New("the chosen trees are not among the trees of the application")
	ErrNotFound         = errors.New("application not found")
	ErrInvalidRepeat    = errors.New("invalid schedule repetition")
	ErrInvalidRepeatEnd = errors.New("invalid end of the schedule repetition")
	ErrReminderOutdated = errors.New("the reminder is for an occurrence that is no longer due")
	ErrInvalidNextOn    = errors.New("invalid schedule date")
	ErrScheduleNotFound = errors.New("schedule not found")
	ErrInvalidCase      = errors.New("the treatment step has no case")
)
