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

func (s *Scheduler) Tick(ctx context.Context, now time.Time) error {
	result, err := s.queries.Handle(ctx, app.FindDueRemindersQuery{Now: now})
	if err != nil {
		return err
	}
	ids, ok := result.([]uuid.UUID)
	if !ok {
		return UnexpectedResultError{result: result}
	}
	var errs []error
	for _, id := range ids {
		if err := s.remind(ctx, id, now); err != nil {
			errs = append(errs, fmt.Errorf("schedule %s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Scheduler) remind(ctx context.Context, id uuid.UUID, now time.Time) error {
	sent, err := s.commands.Handle(ctx, app.SendReminderCmd{ScheduleID: id, Now: now})
	if err != nil {
		return err
	}
	if len(sent) == 0 {
		return nil
	}
	if _, err = s.commands.Handle(ctx, app.MarkReminderSentCmd{ScheduleID: id, At: now}); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "Reminder sent", "schedule_id", id)
	return nil
}

func New(queries cqs.QueryHandler, commands cqs.CommandHandler, interval, timeout time.Duration, log *slog.Logger) *Scheduler {
	return &Scheduler{queries: queries, commands: commands, interval: interval, timeout: timeout, log: log}
}
