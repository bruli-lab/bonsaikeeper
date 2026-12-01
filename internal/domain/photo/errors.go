package photo

import "errors"

var (
	ErrInvalidImage      = errors.New("invalid image")
	ErrUnsupportedFormat = errors.New("unsupported image format")
	ErrTooLarge          = errors.New("image file too large")
	ErrTooManyPixels     = errors.New("image has too many pixels")
	ErrInvalidCaption    = errors.New("invalid photo caption")
	ErrInvalidTakenOn    = errors.New("invalid photo date")
	ErrInvalidOwner      = errors.New("invalid photo owner")
	ErrInvalidSubject    = errors.New("invalid photo subject")
	ErrInvalidSize       = errors.New("invalid photo size")
	ErrNotFound          = errors.New("photo not found")
)
