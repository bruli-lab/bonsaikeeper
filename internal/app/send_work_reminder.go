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

const SendWorkReminderCmdName = "send_work_reminder"

type SendWorkReminderCmd struct {
	PlannedWorkID uuid.UUID
	Now           time.Time
}

func (SendWorkReminderCmd) Name() string {
	return SendWorkReminderCmdName
}

type SendWorkReminder struct {
	users   UserRepository
	trees   TreeRepository
	planned PlannedWorkRepository
	tracer  trace.Tracer
}

func (h *SendWorkReminder) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "SendWorkReminder")
	defer span.End()
	co, ok := cmd.(SendWorkReminderCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SendWorkReminderCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", co.PlannedWorkID.String()))
	p, err := h.planned.FindByID(ctx, co.PlannedWorkID)
	if err != nil {
		return nil, recordError(span, err)
	}
	slot, err := newReminderClock(h.users).slot(ctx, p, co.Now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !slot.due {
		span.SetStatus(codes.Ok, "reminder not due")
		return nil, nil
	}
	owner, reminders := slot.owner, slot.owner.Reminders()
	names, err := treeNames(ctx, h.trees, owner.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Bool("reminder.repeated", slot.repeated))
	span.SetStatus(codes.Ok, "reminder due")
	return []event.Event{WorkReminderDue{
		BasicEvent: event.NewBasicEvent(WorkReminderDueEventName, uuid.New(), p.ID().String()),
		OwnerID:    owner.ID(), Topic: reminders.Topic(), Locale: reminders.Locale(), Repeated: slot.repeated, Slot: slot.at, Work: plannedViewOf(p, names),
	}}, nil
}

func NewSendWorkReminder(users UserRepository, trees TreeRepository, planned PlannedWorkRepository, tracer trace.Tracer) *SendWorkReminder {
	return &SendWorkReminder{users: users, trees: trees, planned: planned, tracer: tracer}
}
