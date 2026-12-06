package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

type UnexpectedResultError struct {
	result any
}

func (e UnexpectedResultError) Error() string {
	return fmt.Sprintf("unexpected due reminders result %T", e.result)
}

type Scheduler struct {
	queries  cqs.QueryHandler
	commands cqs.CommandHandler
	interval time.Duration
	timeout  time.Duration
	log      *slog.Logger
}

func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		s.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	tickCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if err := s.Tick(tickCtx, time.Now()); err != nil && !errors.Is(err, context.Canceled) {
		s.log.ErrorContext(ctx, "Error sending reminders", "err", err)
	}
}

type reminderKind struct {
	label string
	query cqs.Query
	send  func(id uuid.UUID) cqs.Command
	mark  func(id uuid.UUID) cqs.Command
}

func reminderKinds(now time.Time) []reminderKind {
	return []reminderKind{
		{
			label: "schedule", query: app.FindDueRemindersQuery{Now: now},
			send: func(id uuid.UUID) cqs.Command { return app.SendReminderCmd{ScheduleID: id, Now: now} },
			mark: func(id uuid.UUID) cqs.Command { return app.MarkReminderSentCmd{ScheduleID: id, At: now} },
		},
		{
			label: "planned work", query: app.FindDueWorkRemindersQuery{Now: now},
			send: func(id uuid.UUID) cqs.Command { return app.SendWorkReminderCmd{PlannedWorkID: id, Now: now} },
			mark: func(id uuid.UUID) cqs.Command { return app.MarkWorkReminderSentCmd{PlannedWorkID: id, At: now} },
		},
		{
			label: "memo", query: app.FindDueMemoRemindersQuery{Now: now},
			send: func(id uuid.UUID) cqs.Command { return app.SendMemoReminderCmd{MemoID: id, Now: now} },
			mark: func(id uuid.UUID) cqs.Command { return app.MarkMemoReminderSentCmd{MemoID: id, At: now} },
		},
		{
			label: "feeding plan", query: app.FindDueFeedingRemindersQuery{Now: now},
			send: func(id uuid.UUID) cqs.Command { return app.SendFeedingReminderCmd{PlanID: id, Now: now} },
			mark: func(id uuid.UUID) cqs.Command { return app.MarkFeedingReminderSentCmd{PlanID: id, At: now} },
		},
	}
}

func (s *Scheduler) Tick(ctx context.Context, now time.Time) error {
	var errs []error
	for _, kind := range reminderKinds(now) {
		if err := s.tickKind(ctx, &kind); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Scheduler) tickKind(ctx context.Context, kind *reminderKind) error {
	result, err := s.queries.Handle(ctx, kind.query)
	if err != nil {
		return err
	}
	ids, ok := result.([]uuid.UUID)
	if !ok {
		return UnexpectedResultError{result: result}
	}
	var errs []error
	for _, id := range ids {
		if err := s.remind(ctx, kind, id); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", kind.label, id, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Scheduler) remind(ctx context.Context, kind *reminderKind, id uuid.UUID) error {
	sent, err := s.commands.Handle(ctx, kind.send(id))
	if err != nil {
		return err
	}
	if len(sent) == 0 {
		return nil
	}
	if _, err = s.commands.Handle(ctx, kind.mark(id)); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "Reminder sent", "kind", kind.label, "id", id)
	return nil
}

func New(queries cqs.QueryHandler, commands cqs.CommandHandler, interval, timeout time.Duration, log *slog.Logger) *Scheduler {
	return &Scheduler{queries: queries, commands: commands, interval: interval, timeout: timeout, log: log}
}
