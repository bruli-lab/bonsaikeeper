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

const CreateScheduleCmdName = "create_schedule"

type CreateScheduleCmd struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Input      ScheduleInput
	SpeciesIDs []uuid.UUID
	DoneOn     string
	At         time.Time
}

func (CreateScheduleCmd) Name() string {
	return CreateScheduleCmdName
}

type CreateSchedule struct {
	writer scheduleWriter
	tracer trace.Tracer
}

func (c *CreateSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateSchedule")
	defer span.End()
	co, ok := cmd.(CreateScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	parsed, now, err := c.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	s, err := care.NewSchedule(co.ID, co.OwnerID, &parsed.plan, co.SpeciesIDs, parsed.repeat, parsed.nextOn, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if co.DoneOn != "" {
		doneOn, err := care.ParseDate(co.DoneOn)
		if err != nil {
			return nil, recordError(span, err)
		}
		finished, err := s.Do(doneOn, now)
		if err != nil {
			return nil, recordError(span, err)
		}
		if finished {
			span.SetStatus(codes.Ok, "one-off schedule already done")
			return nil, nil
		}
	}
	if err = c.writer.schedules.Add(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule created")
	return nil, nil
}

func NewCreateSchedule(users UserRepository, products ProductRepository, schedules ScheduleRepository, tracer trace.Tracer) *CreateSchedule {
	return &CreateSchedule{writer: scheduleWriter{users: users, products: products, schedules: schedules}, tracer: tracer}
}
