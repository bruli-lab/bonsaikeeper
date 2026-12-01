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

const UpdateApplicationCmdName = "update_application"

type UpdateApplicationCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   ApplicationInput
	TreeIDs []uuid.UUID
	At      time.Time
}

func (UpdateApplicationCmd) Name() string {
	return UpdateApplicationCmdName
}

type UpdateApplication struct {
	writer applicationWriter
	tracer trace.Tracer
}

func (u *UpdateApplication) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateApplication")
	defer span.End()
	co, ok := cmd.(UpdateApplicationCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateApplicationCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("application.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	a, err := findOwnApplication(ctx, u.writer.applications, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, now, err := u.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = a.Update(&details, now); err != nil {
		return nil, recordError(span, err)
	}
	if co.TreeIDs != nil {
		if err = a.KeepTrees(co.TreeIDs, now); err != nil {
			return nil, recordError(span, err)
		}
	}
	if err = u.writer.applications.Update(ctx, a); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "application updated")
	return nil, nil
}

func NewUpdateApplication(users UserRepository, products ProductRepository, applications ApplicationRepository, tracer trace.Tracer) *UpdateApplication {
	return &UpdateApplication{writer: applicationWriter{users: users, products: products, applications: applications}, tracer: tracer}
}
