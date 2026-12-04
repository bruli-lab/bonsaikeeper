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

const DeleteDoneMemoCmdName = "delete_done_memo"

type DeleteDoneMemoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteDoneMemoCmd) Name() string {
	return DeleteDoneMemoCmdName
}

type DeleteDoneMemo struct {
	done   DoneMemoRepository
	tracer trace.Tracer
}

func (d *DeleteDoneMemo) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteDoneMemo")
	defer span.End()
	co, ok := cmd.(DeleteDoneMemoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteDoneMemoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("done_memo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnDoneMemo(ctx, d.done, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.done.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "done memo deleted")
	return nil, nil
}

func NewDeleteDoneMemo(done DoneMemoRepository, tracer trace.Tracer) *DeleteDoneMemo {
	return &DeleteDoneMemo{done: done, tracer: tracer}
}
