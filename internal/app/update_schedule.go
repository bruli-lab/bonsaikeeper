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

const UpdateScheduleCmdName = "update_schedule"

type UpdateScheduleCmd struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Input      ScheduleInput
	SpeciesIDs []uuid.UUID
	TreeIDs    []uuid.UUID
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
	if err = u.update(ctx, s, &co, &parsed, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.schedules.Update(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule updated")
	return nil, nil
}

func (u *UpdateSchedule) update(ctx context.Context, s *care.Schedule, co *UpdateScheduleCmd, parsed *schedulePlan, now time.Time) error {
	if !s.IsStep() {
		return s.Update(&parsed.plan, co.SpeciesIDs, parsed.repeat, parsed.nextOn, now)
	}
	speciesIDs, err := u.writer.stepSpecies(ctx, co.OwnerID, s.CaseID(), co.TreeIDs)
	if err != nil {
		return err
	}
	return s.UpdateStep(&parsed.plan, speciesIDs, co.TreeIDs, parsed.repeat, parsed.nextOn, now)
}

func NewUpdateSchedule(
	users UserRepository, products ProductRepository, trees TreeRepository, cases CaseRepository, schedules ScheduleRepository, tracer trace.Tracer,
) *UpdateSchedule {
	return &UpdateSchedule{writer: scheduleWriter{users: users, products: products, trees: trees, cases: cases, schedules: schedules}, tracer: tracer}
}
