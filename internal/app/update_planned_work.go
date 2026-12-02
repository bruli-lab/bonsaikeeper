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

const UpdatePlannedWorkCmdName = "update_planned_work"

type UpdatePlannedWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   WorkInput
	At      time.Time
}

func (UpdatePlannedWorkCmd) Name() string {
	return UpdatePlannedWorkCmdName
}

type UpdatePlannedWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (u *UpdatePlannedWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdatePlannedWork")
	defer span.End()
	co, ok := cmd.(UpdatePlannedWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdatePlannedWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	p, err := findOwnPlanned(ctx, u.writer.planned, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.parse(work.ErrInvalidDueOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := u.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.Update(&details, today, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.planned.Update(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work updated")
	return nil, nil
}

func NewUpdatePlannedWork(users UserRepository, planned PlannedWorkRepository, tracer trace.Tracer) *UpdatePlannedWork {
	return &UpdatePlannedWork{writer: workWriter{users: users, planned: planned}, tracer: tracer}
}
