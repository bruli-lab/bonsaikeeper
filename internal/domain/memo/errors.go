package memo

import "errors"

var (
	ErrInvalidOwner  = errors.New("invalid reminder owner")
	ErrInvalidTitle  = errors.New("invalid reminder title")
	ErrInvalidNotes  = errors.New("invalid reminder notes")
	ErrInvalidTree   = errors.New("invalid reminder tree")
	ErrInactiveTree  = errors.New("reminder can only be for an active tree")
	ErrInvalidDueOn  = errors.New("invalid reminder date")
	ErrInvalidDoneOn = errors.New("invalid date the reminder was done")
	ErrNoCaseTrees   = errors.New("reminder of a case needs at least one tree of the case")
	ErrNotFound      = errors.New("reminder not found")
	ErrDoneNotFound  = errors.New("done reminder not found")
)
