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

const MarkFeedingReminderSentCmdName = "mark_feeding_reminder_sent"

type MarkFeedingReminderSentCmd struct {
	PlanID uuid.UUID
	At     time.Time
}

func (MarkFeedingReminderSentCmd) Name() string {
	return MarkFeedingReminderSentCmdName
}

type MarkFeedingReminderSent struct {
	plans  FeedingPlanRepository
	tracer trace.Tracer
}

func (m *MarkFeedingReminderSent) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := m.tracer.Start(ctx, "MarkFeedingReminderSent")
	defer span.End()
	co, ok := cmd.(MarkFeedingReminderSentCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(MarkFeedingReminderSentCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", co.PlanID.String()))
	if err := m.plans.MarkReminded(ctx, co.PlanID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "feeding plan reminder marked as sent")
	return nil, nil
}

func NewMarkFeedingReminderSent(plans FeedingPlanRepository, tracer trace.Tracer) *MarkFeedingReminderSent {
	return &MarkFeedingReminderSent{plans: plans, tracer: tracer}
}
