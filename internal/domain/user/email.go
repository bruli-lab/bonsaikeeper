package user

import (
	"net/mail"
	"strings"
)

const maxEmailLength = 254

type Email struct {
	value string
}

func ParseEmail(value string) (Email, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || len(value) > maxEmailLength {
		return Email{}, ErrInvalidEmail
	}
	return Email{value: value}, nil
}

func (e Email) String() string {
	return e.value
}
