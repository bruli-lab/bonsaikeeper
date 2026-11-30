package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateProfileCmdName = "update_profile"

type UpdateProfileCmd struct {
	UserID   uuid.UUID
	UserName string
	Timezone string
	At       time.Time
}

func (UpdateProfileCmd) Name() string {
	return UpdateProfileCmdName
}

type UpdateProfile struct {
	users  UserRepository
	tracer trace.Tracer
}

func (u UpdateProfile) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateProfile")
	defer span.End()
	co, ok := cmd.(UpdateProfileCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateProfileCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.UserID.String()))
	name, err := user.ParseName(co.UserName)
	if err != nil {
		return nil, recordError(span, err)
	}
	timezone, err := user.ParseTimezone(co.Timezone)
	if err != nil {
		return nil, recordError(span, err)
	}
	found, err := u.users.FindByID(ctx, co.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	found.UpdateProfile(name, timezone, co.At)
	if err = u.users.Update(ctx, found); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "profile updated")
	return nil, nil
}

func NewUpdateProfile(users UserRepository, tracer trace.Tracer) *UpdateProfile {
	return &UpdateProfile{users: users, tracer: tracer}
}
