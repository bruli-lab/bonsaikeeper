package user

import "errors"

var (
	ErrInvalidEmail        = errors.New("invalid email")
	ErrInvalidName         = errors.New("invalid name")
	ErrInvalidPassword     = errors.New("invalid password")
	ErrInvalidTimezone     = errors.New("invalid timezone")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrEmailInUse          = errors.New("email already in use")
	ErrRegistrationClosed  = errors.New("registration closed")
	ErrNotFound            = errors.New("user not found")
	ErrEmptyHash           = errors.New("empty password hash")
	ErrInvalidRole         = errors.New("invalid role")
	ErrForbidden           = errors.New("forbidden")
	ErrInvalidTopic        = errors.New("invalid ntfy topic")
	ErrInvalidReminderTime = errors.New("invalid reminder time")
)
