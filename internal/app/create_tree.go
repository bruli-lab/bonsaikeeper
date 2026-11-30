package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateTreeCmdName = "create_tree"

type CreateTreeCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   TreeInput
	At      time.Time
}

func (CreateTreeCmd) Name() string {
	return CreateTreeCmdName
}

type CreateTree struct {
	writer treeWriter
	tracer trace.Tracer
}

func (c CreateTree) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateTree")
	defer span.End()
	co, ok := cmd.(CreateTreeCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateTreeCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	details, now, err := c.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	t, err := tree.New(co.ID, co.OwnerID, &details, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.writer.trees.Add(ctx, t); err != nil {
		return nil, recordError(span, err)
	}
	if err = c.writer.selectSpecies(ctx, co.OwnerID, details.SpeciesID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree created")
	return nil, nil
}

func NewCreateTree(users UserRepository, speciesRepo SpeciesRepository, trees TreeRepository, tracer trace.Tracer) *CreateTree {
	return &CreateTree{writer: treeWriter{users: users, species: speciesRepo, trees: trees}, tracer: tracer}
}
