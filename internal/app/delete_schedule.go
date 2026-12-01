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

const DeleteScheduleCmdName = "delete_schedule"

type DeleteScheduleCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteScheduleCmd) Name() string {
	return DeleteScheduleCmdName
}

type DeleteSchedule struct {
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (d *DeleteSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteSchedule")
	defer span.End()
	co, ok := cmd.(DeleteScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnSchedule(ctx, d.schedules, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.schedules.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule deleted")
	return nil, nil
}

func NewDeleteSchedule(schedules ScheduleRepository, tracer trace.Tracer) *DeleteSchedule {
	return &DeleteSchedule{schedules: schedules, tracer: tracer}
}
