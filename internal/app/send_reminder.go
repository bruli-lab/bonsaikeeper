package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SendReminderCmdName = "send_reminder"

type SendReminderCmd struct {
	ScheduleID uuid.UUID
	Now        time.Time
}

func (SendReminderCmd) Name() string {
	return SendReminderCmdName
}

type SendReminder struct {
	users  UserRepository
	reader scheduleReader
	tracer trace.Tracer
}

func (h *SendReminder) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "SendReminder")
	defer span.End()
	co, ok := cmd.(SendReminderCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SendReminderCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ScheduleID.String()))
	s, err := h.reader.schedules.FindByID(ctx, co.ScheduleID)
	if err != nil {
		return nil, recordError(span, err)
	}
	slot, err := newReminderClock(h.users).slot(ctx, s, co.Now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !slot.due {
		span.SetStatus(codes.Ok, "reminder not due")
		return nil, nil
	}
	owner, reminders := slot.owner, slot.owner.Reminders()
	names, err := h.reader.load(ctx, owner.ID(), reminders.Locale())
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Bool("reminder.repeated", slot.repeated))
	span.SetStatus(codes.Ok, "reminder due")
	return []event.Event{ReminderDue{
		BasicEvent: event.NewBasicEvent(ReminderDueEventName, uuid.New(), s.ID().String()),
		OwnerID:    owner.ID(), Topic: reminders.Topic(), Locale: reminders.Locale(), Repeated: slot.repeated, Slot: slot.at, Schedule: names.scheduleView(s),
	}}, nil
}

func NewSendReminder(
	users UserRepository, speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, schedules ScheduleRepository, tracer trace.Tracer,
) *SendReminder {
	return &SendReminder{
		users:  users,
		reader: scheduleReader{names: applicationReader{species: speciesRepo, products: products, trees: trees}, schedules: schedules},
		tracer: tracer,
	}
}
