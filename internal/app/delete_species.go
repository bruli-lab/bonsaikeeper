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

const DeleteSpeciesCmdName = "delete_species"

type DeleteSpeciesCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
}

func (DeleteSpeciesCmd) Name() string {
	return DeleteSpeciesCmdName
}

type DeleteSpecies struct {
	users   UserRepository
	species SpeciesRepository
	tracer  trace.Tracer
}

func (d DeleteSpecies) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteSpecies")
	defer span.End()
	co, ok := cmd.(DeleteSpeciesCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteSpeciesCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("species.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	if err := requireAdmin(ctx, d.users, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.species.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species deleted")
	return nil, nil
}

func NewDeleteSpecies(users UserRepository, repo SpeciesRepository, tracer trace.Tracer) *DeleteSpecies {
	return &DeleteSpecies{users: users, species: repo, tracer: tracer}
}
