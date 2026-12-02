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

const DeleteWorkCmdName = "delete_work"

type DeleteWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteWorkCmd) Name() string {
	return DeleteWorkCmdName
}

type DeleteWork struct {
	works  WorkRepository
	tracer trace.Tracer
}

func (d *DeleteWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteWork")
	defer span.End()
	co, ok := cmd.(DeleteWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("work.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnWork(ctx, d.works, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.works.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work deleted")
	return nil, nil
}

func NewDeleteWork(works WorkRepository, tracer trace.Tracer) *DeleteWork {
	return &DeleteWork{works: works, tracer: tracer}
}
