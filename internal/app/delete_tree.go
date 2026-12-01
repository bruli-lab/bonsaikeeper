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

const DeleteTreeCmdName = "delete_tree"

type DeleteTreeCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteTreeCmd) Name() string {
	return DeleteTreeCmdName
}

type DeleteTree struct {
	trees  TreeRepository
	store  photoStore
	tracer trace.Tracer
}

func (d *DeleteTree) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteTree")
	defer span.End()
	co, ok := cmd.(DeleteTreeCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteTreeCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnTree(ctx, d.trees, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	photos, err := d.store.photos.FindByTree(ctx, co.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = d.trees.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	for _, p := range photos {
		d.store.discard(ctx, p.ID())
	}
	span.SetStatus(codes.Ok, "tree deleted")
	return nil, nil
}

func NewDeleteTree(trees TreeRepository, photos PhotoRepository, storage PhotoStorage, tracer trace.Tracer) *DeleteTree {
	return &DeleteTree{trees: trees, store: photoStore{photos: photos, storage: storage}, tracer: tracer}
}
