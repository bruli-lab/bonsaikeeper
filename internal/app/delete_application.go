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

const DeleteApplicationCmdName = "delete_application"

type DeleteApplicationCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteApplicationCmd) Name() string {
	return DeleteApplicationCmdName
}

type DeleteApplication struct {
	applications ApplicationRepository
	tracer       trace.Tracer
}

func (d *DeleteApplication) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteApplication")
	defer span.End()
	co, ok := cmd.(DeleteApplicationCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteApplicationCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("application.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnApplication(ctx, d.applications, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.applications.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "application deleted")
	return nil, nil
}

func NewDeleteApplication(applications ApplicationRepository, tracer trace.Tracer) *DeleteApplication {
	return &DeleteApplication{applications: applications, tracer: tracer}
}
