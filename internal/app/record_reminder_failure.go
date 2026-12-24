package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const RecordReminderFailureCmdName = "record_reminder_failure"

type RecordReminderFailureCmd struct {
	OwnerID uuid.UUID
	Topic   string
	Reason  alert.FailureReason
	At      time.Time
}

func (RecordReminderFailureCmd) Name() string {
	return RecordReminderFailureCmdName
}

type RecordReminderFailure struct {
	failures ReminderFailureRepository
	tracer   trace.Tracer
}

func (h *RecordReminderFailure) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "RecordReminderFailure")
	defer span.End()
	co, ok := cmd.(RecordReminderFailureCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RecordReminderFailureCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()), attribute.String("failure.reason", string(co.Reason)))
	if err := h.failures.Record(ctx, co.OwnerID, co.Topic, co.Reason, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "reminder failure recorded")
	return nil, nil
}

func NewRecordReminderFailure(failures ReminderFailureRepository, tracer trace.Tracer) *RecordReminderFailure {
	return &RecordReminderFailure{failures: failures, tracer: tracer}
}
