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

const UpdateTreeCmdName = "update_tree"

type UpdateTreeCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   TreeInput
	At      time.Time
}

func (UpdateTreeCmd) Name() string {
	return UpdateTreeCmdName
}

type UpdateTree struct {
	writer treeWriter
	tracer trace.Tracer
}

func (u UpdateTree) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateTree")
	defer span.End()
	co, ok := cmd.(UpdateTreeCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateTreeCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	t, err := findOwnTree(ctx, u.writer.trees, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, now, err := u.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = t.Update(&details, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.trees.Update(ctx, t); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.selectSpecies(ctx, co.OwnerID, details.SpeciesID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree updated")
	return nil, nil
}

func NewUpdateTree(users UserRepository, speciesRepo SpeciesRepository, trees TreeRepository, tracer trace.Tracer) *UpdateTree {
	return &UpdateTree{writer: treeWriter{users: users, species: speciesRepo, trees: trees}, tracer: tracer}
}
