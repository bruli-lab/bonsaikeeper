package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindDueRemindersQueryName = "find_due_reminders"

type FindDueRemindersQuery struct {
	Now time.Time
}

func (FindDueRemindersQuery) Name() string {
	return FindDueRemindersQueryName
}

type FindDueReminders struct {
	users     UserRepository
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (f *FindDueReminders) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindDueReminders")
	defer span.End()
	q, ok := query.(FindDueRemindersQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindDueRemindersQueryName, query.Name()))
	}
	candidates, err := f.schedules.FindReminderCandidates(ctx, q.Now)
	if err != nil {
		return nil, recordError(span, err)
	}
	clock := newReminderClock(f.users)
	due := make([]uuid.UUID, 0, len(candidates))
	for _, s := range candidates {
		slot, err := clock.slot(ctx, s, q.Now)
		if err != nil {
			return nil, recordError(span, err)
		}
		if slot.due {
			due = append(due, s.ID())
		}
	}
	span.SetAttributes(attribute.Int("reminders.due", len(due)))
	span.SetStatus(codes.Ok, "due reminders found")
	return due, nil
}

func NewFindDueReminders(users UserRepository, schedules ScheduleRepository, tracer trace.Tracer) *FindDueReminders {
	return &FindDueReminders{users: users, schedules: schedules, tracer: tracer}
}
