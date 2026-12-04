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

const PostponePlannedWorkCmdName = "postpone_planned_work"

type PostponePlannedWorkCmd struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	ExpectedDueOn string
	To            string
	At            time.Time
}

func (PostponePlannedWorkCmd) Name() string {
	return PostponePlannedWorkCmdName
}

type PostponePlannedWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (p *PostponePlannedWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PostponePlannedWork")
	defer span.End()
	co, ok := cmd.(PostponePlannedWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PostponePlannedWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	planned, err := findOwnPlanned(ctx, p.writer.planned, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkExpectedDueOn(planned, co.ExpectedDueOn); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := p.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	to := today.AddDays(1)
	if co.To != "" {
		if to, err = care.ParseDate(co.To); err != nil {
			return nil, recordError(span, work.ErrInvalidDueOn)
		}
	}
	if err = planned.Postpone(to, today, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = p.writer.planned.Update(ctx, planned); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work postponed")
	return nil, nil
}

func NewPostponePlannedWork(users UserRepository, planned PlannedWorkRepository, tracer trace.Tracer) *PostponePlannedWork {
	return &PostponePlannedWork{writer: workWriter{users: users, planned: planned}, tracer: tracer}
}
