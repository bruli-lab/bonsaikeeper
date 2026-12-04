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

const DeleteTreeCmdName = "delete_tree"

type DeleteTreeCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	At      time.Time
}

func (DeleteTreeCmd) Name() string {
	return DeleteTreeCmdName
}

type DeleteTree struct {
	trees  TreeRepository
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
	t, err := findOwnTree(ctx, d.trees, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	t.Delete(co.At)
	if err = d.trees.MarkDeleted(ctx, t); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree marked as deleted")
	return nil, nil
}

func NewDeleteTree(trees TreeRepository, tracer trace.Tracer) *DeleteTree {
	return &DeleteTree{trees: trees, tracer: tracer}
}
