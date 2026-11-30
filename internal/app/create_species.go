package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateSpeciesCmdName = "create_species"

type CreateSpeciesCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
	Input   SpeciesInput
	At      time.Time
}

func (CreateSpeciesCmd) Name() string {
	return CreateSpeciesCmdName
}

type CreateSpecies struct {
	users   UserRepository
	species SpeciesRepository
	tracer  trace.Tracer
}

func (c CreateSpecies) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateSpecies")
	defer span.End()
	co, ok := cmd.(CreateSpeciesCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateSpeciesCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("species.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	if err := requireAdmin(ctx, c.users, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	s, err := species.New(co.ID, &details, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.species.Add(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species created")
	return nil, nil
}

func NewCreateSpecies(users UserRepository, repo SpeciesRepository, tracer trace.Tracer) *CreateSpecies {
	return &CreateSpecies{users: users, species: repo, tracer: tracer}
}
