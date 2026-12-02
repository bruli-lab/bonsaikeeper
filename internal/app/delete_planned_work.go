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

const DeletePlannedWorkCmdName = "delete_planned_work"

type DeletePlannedWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeletePlannedWorkCmd) Name() string {
	return DeletePlannedWorkCmdName
}

type DeletePlannedWork struct {
	planned PlannedWorkRepository
	tracer  trace.Tracer
}

func (d *DeletePlannedWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeletePlannedWork")
	defer span.End()
	co, ok := cmd.(DeletePlannedWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeletePlannedWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnPlanned(ctx, d.planned, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.planned.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work deleted")
	return nil, nil
}

func NewDeletePlannedWork(planned PlannedWorkRepository, tracer trace.Tracer) *DeletePlannedWork {
	return &DeletePlannedWork{planned: planned, tracer: tracer}
}
