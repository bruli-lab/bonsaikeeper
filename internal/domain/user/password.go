package user

import "unicode/utf8"

const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

type Password struct {
	value string
}

func ParsePassword(value string) (Password, error) {
	length := utf8.RuneCountInString(value)
	if !utf8.ValidString(value) || length < MinPasswordLength || length > MaxPasswordLength {
		return Password{}, ErrInvalidPassword
	}
	return Password{value: value}, nil
}

func (p Password) Bytes() []byte {
	return []byte(p.value)
}

func (p Password) IsZero() bool {
	return p.value == ""
}

func (Password) String() string {
	return "[REDACTED]"
}

func (Password) GoString() string {
	return "[REDACTED]"
}
