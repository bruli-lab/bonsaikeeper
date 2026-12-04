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

const MarkWorkReminderSentCmdName = "mark_work_reminder_sent"

type MarkWorkReminderSentCmd struct {
	PlannedWorkID uuid.UUID
	At            time.Time
}

func (MarkWorkReminderSentCmd) Name() string {
	return MarkWorkReminderSentCmdName
}

type MarkWorkReminderSent struct {
	planned PlannedWorkRepository
	tracer  trace.Tracer
}

func (m *MarkWorkReminderSent) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := m.tracer.Start(ctx, "MarkWorkReminderSent")
	defer span.End()
	co, ok := cmd.(MarkWorkReminderSentCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(MarkWorkReminderSentCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", co.PlannedWorkID.String()))
	if err := m.planned.MarkReminded(ctx, co.PlannedWorkID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "reminder marked as sent")
	return nil, nil
}

func NewMarkWorkReminderSent(planned PlannedWorkRepository, tracer trace.Tracer) *MarkWorkReminderSent {
	return &MarkWorkReminderSent{planned: planned, tracer: tracer}
}
