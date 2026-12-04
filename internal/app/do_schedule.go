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

const DoScheduleCmdName = "do_schedule"

type DoScheduleCmd struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	ApplicationID uuid.UUID
	DoneOn        string
	ExpectedDueOn string
	TreeIDs       []uuid.UUID
	At            time.Time
}

func (DoScheduleCmd) Name() string {
	return DoScheduleCmdName
}

type DoSchedule struct {
	users     UserRepository
	trees     TreeRepository
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (d *DoSchedule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DoSchedule")
	defer span.End()
	co, ok := cmd.(DoScheduleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DoScheduleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	s, err := findOwnSchedule(ctx, d.schedules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkExpectedDueOn(s, co.ExpectedDueOn); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, d.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	doneOn := care.DateOf(now)
	if co.DoneOn != "" {
		if doneOn, err = care.ParseDate(co.DoneOn); err != nil {
			return nil, recordError(span, err)
		}
	}
	trees, err := d.trees.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	treeIDs, speciesIDs := targetTrees(trees, s)
	if len(treeIDs) == 0 {
		return nil, recordError(span, care.ErrNoTrees)
	}
	details := s.Details(doneOn)
	a, err := care.New(co.ApplicationID, co.OwnerID, &details, speciesIDs, treeIDs, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	a.LinkCase(s.CaseID())
	if co.TreeIDs != nil {
		if err = a.KeepTrees(co.TreeIDs, now); err != nil {
			return nil, recordError(span, err)
		}
	}
	finished, err := s.Do(doneOn, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = d.schedules.Complete(ctx, s, a, finished); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("trees.count", len(a.TreeIDs())), attribute.Bool("schedule.finished", finished))
	span.SetStatus(codes.Ok, "schedule done")
	return nil, nil
}

func NewDoSchedule(users UserRepository, trees TreeRepository, schedules ScheduleRepository, tracer trace.Tracer) *DoSchedule {
	return &DoSchedule{users: users, trees: trees, schedules: schedules, tracer: tracer}
}

type dated interface {
	DueOn() care.Date
}

func checkExpectedDueOn(s dated, expected string) error {
	if expected != "" && s.DueOn().String() != expected {
		return care.ErrReminderOutdated
	}
	return nil
}
