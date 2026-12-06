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

const SendFeedingReminderCmdName = "send_feeding_reminder"

type SendFeedingReminderCmd struct {
	PlanID uuid.UUID
	Now    time.Time
}

func (SendFeedingReminderCmd) Name() string {
	return SendFeedingReminderCmdName
}

type SendFeedingReminder struct {
	users  UserRepository
	reader planReader
	tracer trace.Tracer
}

func (h *SendFeedingReminder) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "SendFeedingReminder")
	defer span.End()
	co, ok := cmd.(SendFeedingReminderCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SendFeedingReminderCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", co.PlanID.String()))
	p, err := h.reader.plans.FindByID(ctx, co.PlanID)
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
	names, err := h.reader.names.names(ctx, owner.ID(), reminders.Locale())
	if err != nil {
		return nil, recordError(span, err)
	}
	agenda := names.planAgenda(p)
	if agenda == nil {
		span.SetStatus(codes.Ok, "no pending week")
		return nil, nil
	}
	span.SetStatus(codes.Ok, "reminder due")
	return []event.Event{FeedingReminderDue{
		BasicEvent: event.NewBasicEvent(FeedingReminderDueEventName, uuid.New(), p.ID().String()),
		OwnerID:    owner.ID(), Topic: reminders.Topic(), Locale: reminders.Locale(), Slot: slot.at, Plan: *agenda,
	}}, nil
}

func NewSendFeedingReminder(
	users UserRepository, speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, plans FeedingPlanRepository, tracer trace.Tracer,
) *SendFeedingReminder {
	return &SendFeedingReminder{
		users:  users,
		reader: planReader{names: applicationReader{species: speciesRepo, products: products, trees: trees}, plans: plans},
		tracer: tracer,
	}
}
