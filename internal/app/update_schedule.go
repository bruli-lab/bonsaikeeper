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

const UpdateScheduleCmdName = "update_schedule"

type UpdateScheduleCmd struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Input      ScheduleInput
	SpeciesIDs []uuid.UUID
	At         time.Time
}

func (UpdateScheduleCmd) Name() string {
	return UpdateScheduleCmdName
}

type UpdateSchedule struct {
	writer scheduleWriter
	tracer trace.Tracer
}

func (u *UpdateSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateSchedule")
	defer span.End()
	co, ok := cmd.(UpdateScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	s, err := findOwnSchedule(ctx, u.writer.schedules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	parsed, now, err := u.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = s.Update(&parsed.plan, co.SpeciesIDs, parsed.repeat, parsed.nextOn, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.schedules.Update(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule updated")
	return nil, nil
}

func NewUpdateSchedule(users UserRepository, products ProductRepository, schedules ScheduleRepository, tracer trace.Tracer) *UpdateSchedule {
	return &UpdateSchedule{writer: scheduleWriter{users: users, products: products, schedules: schedules}, tracer: tracer}
}
