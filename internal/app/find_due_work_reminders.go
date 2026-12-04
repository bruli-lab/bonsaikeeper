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

const FindDueWorkRemindersQueryName = "find_due_work_reminders"

type FindDueWorkRemindersQuery struct {
	Now time.Time
}

func (FindDueWorkRemindersQuery) Name() string {
	return FindDueWorkRemindersQueryName
}

type FindDueWorkReminders struct {
	users   UserRepository
	planned PlannedWorkRepository
	tracer  trace.Tracer
}

func (f *FindDueWorkReminders) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindDueWorkReminders")
	defer span.End()
	q, ok := query.(FindDueWorkRemindersQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindDueWorkRemindersQueryName, query.Name()))
	}
	candidates, err := f.planned.FindReminderCandidates(ctx, q.Now)
	if err != nil {
		return nil, recordError(span, err)
	}
	clock := newReminderClock(f.users)
	due := make([]uuid.UUID, 0, len(candidates))
	for _, p := range candidates {
		slot, err := clock.slot(ctx, p, q.Now)
		if err != nil {
			return nil, recordError(span, err)
		}
		if slot.due {
			due = append(due, p.ID())
		}
	}
	span.SetAttributes(attribute.Int("reminders.due", len(due)))
	span.SetStatus(codes.Ok, "due work reminders found")
	return due, nil
}

func NewFindDueWorkReminders(users UserRepository, planned PlannedWorkRepository, tracer trace.Tracer) *FindDueWorkReminders {
	return &FindDueWorkReminders{users: users, planned: planned, tracer: tracer}
}
