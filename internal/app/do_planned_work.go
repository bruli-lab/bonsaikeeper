package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DoPlannedWorkCmdName = "do_planned_work"

type DoPlannedWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	WorkID  uuid.UUID
	DoneOn  string
	At      time.Time
}

func (DoPlannedWorkCmd) Name() string {
	return DoPlannedWorkCmdName
}

type DoPlannedWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (d *DoPlannedWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DoPlannedWork")
	defer span.End()
	co, ok := cmd.(DoPlannedWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DoPlannedWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("planned_work.id", co.ID.String()), attribute.String("work.id", co.WorkID.String()), attribute.String("user.id", co.OwnerID.String()),
	)
	planned, err := findOwnPlanned(ctx, d.writer.planned, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := d.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	doneOn := today
	if co.DoneOn != "" {
		if doneOn, err = care.ParseDate(co.DoneOn); err != nil {
			return nil, recordError(span, work.ErrInvalidDoneOn)
		}
	}
	w, err := planned.Do(co.WorkID, doneOn, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = d.writer.planned.Complete(ctx, planned, w); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work done")
	return nil, nil
}

func NewDoPlannedWork(users UserRepository, planned PlannedWorkRepository, tracer trace.Tracer) *DoPlannedWork {
	return &DoPlannedWork{writer: workWriter{users: users, planned: planned}, tracer: tracer}
}
