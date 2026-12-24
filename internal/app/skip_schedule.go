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

const SkipScheduleCmdName = "skip_schedule"

type SkipScheduleCmd struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	ExpectedDueOn string
	At            time.Time
}

func (SkipScheduleCmd) Name() string {
	return SkipScheduleCmdName
}

type SkipSchedule struct {
	users     UserRepository
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (k *SkipSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := k.tracer.Start(ctx, "SkipSchedule")
	defer span.End()
	co, ok := cmd.(SkipScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SkipScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	s, err := findOwnSchedule(ctx, k.schedules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkExpectedDueOn(s, co.ExpectedDueOn); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, k.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	finished, err := s.Skip(care.DateOf(now), now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if finished {
		err = k.schedules.Delete(ctx, s.ID())
	} else {
		err = k.schedules.Update(ctx, s)
	}
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Bool("schedule.finished", finished))
	span.SetStatus(codes.Ok, "schedule skipped")
	return nil, nil
}

func NewSkipSchedule(users UserRepository, schedules ScheduleRepository, tracer trace.Tracer) *SkipSchedule {
	return &SkipSchedule{users: users, schedules: schedules, tracer: tracer}
}
