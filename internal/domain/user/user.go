package user

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type User struct {
	id           uuid.UUID
	email        Email
	name         Name
	timezone     Timezone
	role         Role
	passwordHash string
	reminders    Reminders
	dosing       care.Dosing
	thresholds   alert.Thresholds
	createdAt    time.Time
	updatedAt    time.Time
}

func New(id uuid.UUID, email Email, name Name, timezone Timezone, role Role, passwordHash string, now time.Time) (*User, error) {
	if passwordHash == "" {
		return nil, ErrEmptyHash
	}
	if _, err := ParseRole(role.String()); err != nil {
		return nil, err
	}
	return &User{
		id: id, email: email, name: name, timezone: timezone, role: role, passwordHash: passwordHash, reminders: DefaultReminders(), dosing: care.DefaultDosing(),
		thresholds: alert.DefaultThresholds(), createdAt: now, updatedAt: now,
	}, nil
}

func Restore(id uuid.UUID, email Email, name Name, timezone Timezone, role Role, passwordHash string, createdAt, updatedAt time.Time) *User {
	return &User{
		id: id, email: email, name: name, timezone: timezone, role: role, passwordHash: passwordHash, reminders: DefaultReminders(),
		dosing: care.DefaultDosing(), thresholds: alert.DefaultThresholds(), createdAt: createdAt, updatedAt: updatedAt,
	}
}

func (u *User) RestoreReminders(r Reminders) {
	u.reminders = r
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

func (u *User) Role() Role {
	return u.role
}

func (u *User) IsAdmin() bool {
	return u.role == RoleAdmin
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

func (u *User) Reminders() Reminders {
	return u.reminders
}

func (u *User) SetReminders(r Reminders, now time.Time) {
	u.reminders = r
	u.updatedAt = now
}

func (u *User) Dosing() care.Dosing {
	return u.dosing
}

func (u *User) RestoreDosing(d care.Dosing) {
	u.dosing = d
}

func (u *User) SetDosing(d care.Dosing, now time.Time) error {
	if d.IsZero() {
		return care.ErrInvalidDosing
	}
	u.dosing = d
	u.updatedAt = now
	return nil
}

func (u *User) AlertThresholds() alert.Thresholds {
	return u.thresholds
}

func (u *User) RestoreAlertThresholds(t alert.Thresholds) {
	u.thresholds = t
}

func (u *User) SetAlertThresholds(t alert.Thresholds, now time.Time) error {
	if err := t.Validate(); err != nil {
		return err
	}
	u.thresholds = t
	u.updatedAt = now
	return nil
}
