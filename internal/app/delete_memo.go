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

const DeleteMemoCmdName = "delete_memo"

type DeleteMemoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteMemoCmd) Name() string {
	return DeleteMemoCmdName
}

type DeleteMemo struct {
	memos  MemoRepository
	tracer trace.Tracer
}

func (d *DeleteMemo) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteMemo")
	defer span.End()
	co, ok := cmd.(DeleteMemoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteMemoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnMemo(ctx, d.memos, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.memos.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo deleted")
	return nil, nil
}

func NewDeleteMemo(memos MemoRepository, tracer trace.Tracer) *DeleteMemo {
	return &DeleteMemo{memos: memos, tracer: tracer}
}
