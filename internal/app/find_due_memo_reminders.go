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

const FindDueMemoRemindersQueryName = "find_due_memo_reminders"

type FindDueMemoRemindersQuery struct {
	Now time.Time
}

func (FindDueMemoRemindersQuery) Name() string {
	return FindDueMemoRemindersQueryName
}

type FindDueMemoReminders struct {
	users  UserRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (f *FindDueMemoReminders) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindDueMemoReminders")
	defer span.End()
	q, ok := query.(FindDueMemoRemindersQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindDueMemoRemindersQueryName, query.Name()))
	}
	candidates, err := f.memos.FindReminderCandidates(ctx, q.Now)
	if err != nil {
		return nil, recordError(span, err)
	}
	clock := newReminderClock(f.users)
	due := make([]uuid.UUID, 0, len(candidates))
	for _, m := range candidates {
		slot, err := clock.slot(ctx, m, q.Now)
		if err != nil {
			return nil, recordError(span, err)
		}
		if slot.due {
			due = append(due, m.ID())
		}
	}
	span.SetAttributes(attribute.Int("reminders.due", len(due)))
	span.SetStatus(codes.Ok, "due memo reminders found")
	return due, nil
}

func NewFindDueMemoReminders(users UserRepository, memos MemoRepository, tracer trace.Tracer) *FindDueMemoReminders {
	return &FindDueMemoReminders{users: users, memos: memos, tracer: tracer}
}
