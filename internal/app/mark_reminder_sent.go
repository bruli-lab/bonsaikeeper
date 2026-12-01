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

const MarkReminderSentCmdName = "mark_reminder_sent"

type MarkReminderSentCmd struct {
	ScheduleID uuid.UUID
	At         time.Time
}

func (MarkReminderSentCmd) Name() string {
	return MarkReminderSentCmdName
}

type MarkReminderSent struct {
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (m *MarkReminderSent) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := m.tracer.Start(ctx, "MarkReminderSent")
	defer span.End()
	co, ok := cmd.(MarkReminderSentCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(MarkReminderSentCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ScheduleID.String()))
	if err := m.schedules.MarkReminded(ctx, co.ScheduleID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "reminder marked as sent")
	return nil, nil
}

func NewMarkReminderSent(schedules ScheduleRepository, tracer trace.Tracer) *MarkReminderSent {
	return &MarkReminderSent{schedules: schedules, tracer: tracer}
}
