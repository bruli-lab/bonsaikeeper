package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SelectSpeciesCmdName = "select_species"

type SelectSpeciesCmd struct {
	UserID     uuid.UUID
	SpeciesIDs []uuid.UUID
	At         time.Time
}

func (SelectSpeciesCmd) Name() string {
	return SelectSpeciesCmdName
}

type SelectSpecies struct {
	species SpeciesRepository
	tracer  trace.Tracer
}

func (s SelectSpecies) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := s.tracer.Start(ctx, "SelectSpecies")
	defer span.End()
	co, ok := cmd.(SelectSpeciesCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SelectSpeciesCmdName, cmd.Name()))
	}
	ids := slices.Clone(co.SpeciesIDs)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	ids = slices.Compact(ids)
	span.SetAttributes(attribute.String("user.id", co.UserID.String()), attribute.Int("species.selected", len(ids)))
	if err := s.species.ReplaceSelection(ctx, co.UserID, ids, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species selected")
	return nil, nil
}

func NewSelectSpecies(repo SpeciesRepository, tracer trace.Tracer) *SelectSpecies {
	return &SelectSpecies{species: repo, tracer: tracer}
}
