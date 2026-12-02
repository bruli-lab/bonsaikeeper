package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateWorkCmdName = "update_work"

type UpdateWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   WorkInput
	At      time.Time
}

func (UpdateWorkCmd) Name() string {
	return UpdateWorkCmdName
}

type UpdateWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (u *UpdateWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateWork")
	defer span.End()
	co, ok := cmd.(UpdateWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("work.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	w, err := findOwnWork(ctx, u.writer.works, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.parse(work.ErrInvalidDoneOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := u.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = w.Update(&details, today, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.works.Update(ctx, w); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work updated")
	return nil, nil
}

func NewUpdateWork(users UserRepository, works WorkRepository, tracer trace.Tracer) *UpdateWork {
	return &UpdateWork{writer: workWriter{users: users, works: works}, tracer: tracer}
}
