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

const PauseScheduleCmdName = "pause_schedule"

type PauseScheduleCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Paused  bool
	At      time.Time
}

func (PauseScheduleCmd) Name() string {
	return PauseScheduleCmdName
}

type PauseSchedule struct {
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (p *PauseSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PauseSchedule")
	defer span.End()
	co, ok := cmd.(PauseScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PauseScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()), attribute.Bool("paused", co.Paused))
	s, err := findOwnSchedule(ctx, p.schedules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	s.SetPaused(co.Paused, co.At)
	if err = p.schedules.Update(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule paused")
	return nil, nil
}

func NewPauseSchedule(schedules ScheduleRepository, tracer trace.Tracer) *PauseSchedule {
	return &PauseSchedule{schedules: schedules, tracer: tracer}
}
