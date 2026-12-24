package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ClearReminderFailureCmdName = "clear_reminder_failure"

type ClearReminderFailureCmd struct {
	OwnerID uuid.UUID
}

func (ClearReminderFailureCmd) Name() string {
	return ClearReminderFailureCmdName
}

type ClearReminderFailure struct {
	failures ReminderFailureRepository
	tracer   trace.Tracer
}

func (h *ClearReminderFailure) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "ClearReminderFailure")
	defer span.End()
	co, ok := cmd.(ClearReminderFailureCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(ClearReminderFailureCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()))
	if err := h.failures.Clear(ctx, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "reminder failure cleared")
	return nil, nil
}

func NewClearReminderFailure(failures ReminderFailureRepository, tracer trace.Tracer) *ClearReminderFailure {
	return &ClearReminderFailure{failures: failures, tracer: tracer}
}
