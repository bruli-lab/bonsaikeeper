package app

import (
	"context"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateRemindersCmdName = "update_reminders"

type UpdateRemindersCmd struct {
	UserID     uuid.UUID
	Topic      string
	ReminderAt string
	Locale     string
	At         time.Time
}

func (UpdateRemindersCmd) Name() string {
	return UpdateRemindersCmdName
}

type UpdateReminders struct {
	users  UserRepository
	tracer trace.Tracer
}

func (u *UpdateReminders) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateReminders")
	defer span.End()
	co, ok := cmd.(UpdateRemindersCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateRemindersCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.UserID.String()))
	at, err := user.ParseReminderTime(strings.TrimSpace(co.ReminderAt))
	if err != nil {
		return nil, recordError(span, err)
	}
	reminders, err := user.NewReminders(strings.TrimSpace(co.Topic), at, co.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	found, err := u.users.FindByID(ctx, co.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	found.SetReminders(reminders, co.At)
	if err = u.users.Update(ctx, found); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Bool("reminders.enabled", reminders.Enabled()))
	span.SetStatus(codes.Ok, "reminders updated")
	return nil, nil
}

func NewUpdateReminders(users UserRepository, tracer trace.Tracer) *UpdateReminders {
	return &UpdateReminders{users: users, tracer: tracer}
}
