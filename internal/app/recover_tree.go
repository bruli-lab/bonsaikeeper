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

const RecoverTreeCmdName = "recover_tree"

type RecoverTreeCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	At      time.Time
}

func (RecoverTreeCmd) Name() string {
	return RecoverTreeCmdName
}

type RecoverTree struct {
	trees  TreeRepository
	tracer trace.Tracer
}

func (r *RecoverTree) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := r.tracer.Start(ctx, "RecoverTree")
	defer span.End()
	co, ok := cmd.(RecoverTreeCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RecoverTreeCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	t, err := findOwnDeletedTree(ctx, r.trees, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	t.Recover(co.At)
	if err = r.trees.Recover(ctx, t); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree recovered")
	return nil, nil
}

func NewRecoverTree(trees TreeRepository, tracer trace.Tracer) *RecoverTree {
	return &RecoverTree{trees: trees, tracer: tracer}
}
