package work

import "errors"

var (
	ErrInvalidOwner       = errors.New("invalid work owner")
	ErrInvalidTree        = errors.New("invalid work tree")
	ErrNoTrees            = errors.New("planned work needs at least one tree")
	ErrTreeNotPlanned     = errors.New("tree is not in the planned work")
	ErrInactiveTree       = errors.New("work can only be planned for an active tree")
	ErrInvalidKind        = errors.New("invalid kind of work")
	ErrInvalidDoneOn      = errors.New("invalid date the work was done")
	ErrInvalidDueOn       = errors.New("invalid date of the planned work")
	ErrInvalidNotes       = errors.New("invalid work notes")
	ErrMissingNotes       = errors.New("other work needs notes")
	ErrNotFound           = errors.New("work not found")
	ErrPlannedNotFound    = errors.New("planned work not found")
	ErrTemplateNotFound   = errors.New("work template not found")
	ErrTemplateNotForTree = errors.New("work template does not apply to the tree species")
)
