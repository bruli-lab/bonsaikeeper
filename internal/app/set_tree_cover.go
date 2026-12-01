package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SetTreeCoverCmdName = "set_tree_cover"

type SetTreeCoverCmd struct {
	TreeID  uuid.UUID
	PhotoID uuid.UUID
	OwnerID uuid.UUID
	At      time.Time
}

func (SetTreeCoverCmd) Name() string {
	return SetTreeCoverCmdName
}

type SetTreeCover struct {
	trees  TreeRepository
	photos PhotoRepository
	tracer trace.Tracer
}

func (s SetTreeCover) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := s.tracer.Start(ctx, "SetTreeCover")
	defer span.End()
	co, ok := cmd.(SetTreeCoverCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SetTreeCoverCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("tree.id", co.TreeID.String()), attribute.String("photo.id", co.PhotoID.String()), attribute.String("user.id", co.OwnerID.String()),
	)
	t, err := findOwnTree(ctx, s.trees, co.TreeID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	p, err := findOwnTreePhoto(ctx, s.photos, co.PhotoID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if p.TreeID() != t.ID() {
		return nil, recordError(span, photo.ErrNotFound)
	}
	t.SetCover(p.ID(), co.At)
	if err = s.trees.Update(ctx, t); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree cover set")
	return nil, nil
}

func NewSetTreeCover(trees TreeRepository, photos PhotoRepository, tracer trace.Tracer) *SetTreeCover {
	return &SetTreeCover{trees: trees, photos: photos, tracer: tracer}
}
