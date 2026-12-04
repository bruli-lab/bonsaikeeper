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

const PurgeTreeCmdName = "purge_tree"

type PurgeTreeCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (PurgeTreeCmd) Name() string {
	return PurgeTreeCmdName
}

type PurgeTree struct {
	trees  TreeRepository
	store  photoStore
	tracer trace.Tracer
}

func (p *PurgeTree) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PurgeTree")
	defer span.End()
	co, ok := cmd.(PurgeTreeCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PurgeTreeCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnDeletedTree(ctx, p.trees, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	photos, err := p.store.photos.FindByTree(ctx, co.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.trees.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	for _, ph := range photos {
		p.store.discard(ctx, ph.ID())
	}
	span.SetStatus(codes.Ok, "tree purged")
	return nil, nil
}

func NewPurgeTree(trees TreeRepository, photos PhotoRepository, storage PhotoStorage, tracer trace.Tracer) *PurgeTree {
	return &PurgeTree{trees: trees, store: photoStore{photos: photos, storage: storage}, tracer: tracer}
}
