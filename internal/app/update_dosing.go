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

const UpdateDosingCmdName = "update_dosing"

type UpdateDosingCmd struct {
	UserID uuid.UUID
	Dosing DosingInput
	At     time.Time
}

func (UpdateDosingCmd) Name() string {
	return UpdateDosingCmdName
}

type UpdateDosing struct {
	users  UserRepository
	tracer trace.Tracer
}

func (u *UpdateDosing) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateDosing")
	defer span.End()
	co, ok := cmd.(UpdateDosingCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateDosingCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.UserID.String()))
	dosing, err := co.Dosing.dosing()
	if err != nil {
		return nil, recordError(span, err)
	}
	found, err := u.users.FindByID(ctx, co.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = found.SetDosing(dosing, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.users.Update(ctx, found); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "dosing updated")
	return nil, nil
}

func NewUpdateDosing(users UserRepository, tracer trace.Tracer) *UpdateDosing {
	return &UpdateDosing{users: users, tracer: tracer}
}
