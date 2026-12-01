package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const PostponeScheduleCmdName = "postpone_schedule"

type PostponeScheduleCmd struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	To            string
	ExpectedDueOn string
	At            time.Time
}

func (PostponeScheduleCmd) Name() string {
	return PostponeScheduleCmdName
}

type PostponeSchedule struct {
	users     UserRepository
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (p *PostponeSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PostponeSchedule")
	defer span.End()
	co, ok := cmd.(PostponeScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PostponeScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	s, err := findOwnSchedule(ctx, p.schedules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkExpectedDueOn(s, co.ExpectedDueOn); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, p.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	to := care.DateOf(now).AddDays(1)
	if co.To != "" {
		if to, err = care.ParseDate(co.To); err != nil {
			return nil, recordError(span, care.ErrInvalidNextOn)
		}
	}
	if err = s.Postpone(to, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = p.schedules.Update(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule postponed")
	return nil, nil
}

func NewPostponeSchedule(users UserRepository, schedules ScheduleRepository, tracer trace.Tracer) *PostponeSchedule {
	return &PostponeSchedule{users: users, schedules: schedules, tracer: tracer}
}
