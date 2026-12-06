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

const FindDueFeedingRemindersQueryName = "find_due_feeding_reminders"

type FindDueFeedingRemindersQuery struct {
	Now time.Time
}

func (FindDueFeedingRemindersQuery) Name() string {
	return FindDueFeedingRemindersQueryName
}

type FindDueFeedingReminders struct {
	users  UserRepository
	plans  FeedingPlanRepository
	tracer trace.Tracer
}

func (f *FindDueFeedingReminders) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindDueFeedingReminders")
	defer span.End()
	q, ok := query.(FindDueFeedingRemindersQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindDueFeedingRemindersQueryName, query.Name()))
	}
	candidates, err := f.plans.FindReminderCandidates(ctx)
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
	span.SetStatus(codes.Ok, "due feeding plan reminders found")
	return due, nil
}

func NewFindDueFeedingReminders(users UserRepository, plans FeedingPlanRepository, tracer trace.Tracer) *FindDueFeedingReminders {
	return &FindDueFeedingReminders{users: users, plans: plans, tracer: tracer}
}
