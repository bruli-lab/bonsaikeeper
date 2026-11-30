package user

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	id           uuid.UUID
	email        Email
	name         Name
	timezone     Timezone
	passwordHash string
	createdAt    time.Time
	updatedAt    time.Time
}

func New(id uuid.UUID, email Email, name Name, timezone Timezone, passwordHash string, now time.Time) (*User, error) {
	if passwordHash == "" {
		return nil, ErrEmptyHash
	}
	return &User{id: id, email: email, name: name, timezone: timezone, passwordHash: passwordHash, createdAt: now, updatedAt: now}, nil
}

func Restore(id uuid.UUID, email Email, name Name, timezone Timezone, passwordHash string, createdAt, updatedAt time.Time) *User {
	return &User{id: id, email: email, name: name, timezone: timezone, passwordHash: passwordHash, createdAt: createdAt, updatedAt: updatedAt}
}

func (u *User) ID() uuid.UUID {
	return u.id
}

func (u *User) Email() Email {
	return u.email
}

func (u *User) Name() Name {
	return u.name
}

func (u *User) Timezone() Timezone {
	return u.timezone
}

func (u *User) PasswordHash() string {
	return u.passwordHash
}

func (u *User) CreatedAt() time.Time {
	return u.createdAt
}

func (u *User) UpdatedAt() time.Time {
	return u.updatedAt
}

func (u *User) UpdateProfile(name Name, timezone Timezone, now time.Time) {
	u.name = name
	u.timezone = timezone
	u.updatedAt = now
}

func (u *User) ChangePassword(passwordHash string, now time.Time) error {
	if passwordHash == "" {
		return ErrEmptyHash
	}
	u.passwordHash = passwordHash
	u.updatedAt = now
	return nil
}
