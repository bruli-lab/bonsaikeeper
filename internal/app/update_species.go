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

const UpdateSpeciesCmdName = "update_species"

type UpdateSpeciesCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
	Input   SpeciesInput
	At      time.Time
}

func (UpdateSpeciesCmd) Name() string {
	return UpdateSpeciesCmdName
}

type UpdateSpecies struct {
	users   UserRepository
	species SpeciesRepository
	tracer  trace.Tracer
}

func (u UpdateSpecies) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateSpecies")
	defer span.End()
	co, ok := cmd.(UpdateSpeciesCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateSpeciesCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("species.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	if err := requireAdmin(ctx, u.users, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	s, err := u.species.FindByID(ctx, co.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = s.Update(&details, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.species.Update(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species updated")
	return nil, nil
}

func NewUpdateSpecies(users UserRepository, repo SpeciesRepository, tracer trace.Tracer) *UpdateSpecies {
	return &UpdateSpecies{users: users, species: repo, tracer: tracer}
}
