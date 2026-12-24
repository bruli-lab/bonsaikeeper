package fixtures

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

var CreatedAt = time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)

func MustEmail(value string) user.Email {
	return must(user.ParseEmail(value))
}

func MustName(value string) user.Name {
	return must(user.ParseName(value))
}

func MustTimezone(value string) user.Timezone {
	return must(user.ParseTimezone(value))
}

func MustPassword(value string) user.Password {
	return must(user.ParsePassword(value))
}

type UserBuilder struct {
	ID           *uuid.UUID
	Email        *string
	Name         *string
	Timezone     *string
	Role         *user.Role
	PasswordHash *string
	CreatedAt    *time.Time
	Reminders    *user.Reminders
	Dosing       *care.Dosing
	Thresholds   *alert.Thresholds
}

func (b UserBuilder) Build() *user.User {
	createdAt := setData(CreatedAt, b.CreatedAt)
	u := user.Restore(
		setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.ID),
		MustEmail(setData("pau@example.com", b.Email)),
		MustName(setData("Pau", b.Name)),
		MustTimezone(setData("Europe/Madrid", b.Timezone)),
		setData(user.RoleAdmin, b.Role),
		setData("$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g", b.PasswordHash),
		createdAt,
		createdAt,
	)
	u.RestoreReminders(setData(user.DefaultReminders(), b.Reminders))
	u.RestoreDosing(setData(care.DefaultDosing(), b.Dosing))
	u.RestoreAlertThresholds(setData(alert.DefaultThresholds(), b.Thresholds))
	return u
}

func MustReminders(topic, at, locale string) user.Reminders {
	return must(user.NewReminders(topic, must(user.ParseReminderTime(at)), locale))
}

func setData[T any](def T, value *T) T {
	if value != nil {
		return *value
	}
	return def
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
