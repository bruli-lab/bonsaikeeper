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

type Backups struct {
	queries  cqs.QueryHandler
	commands cqs.CommandHandler
	interval time.Duration
	log      *slog.Logger
}

func (b *Backups) Run(ctx context.Context) {
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()
	for {
		if err := b.Tick(ctx, time.Now()); err != nil && !errors.Is(err, context.Canceled) {
			b.log.ErrorContext(ctx, "Error making backups", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b *Backups) Tick(ctx context.Context, now time.Time) error {
	return errors.Join(b.recover(ctx, now), b.backUp(ctx, now))
}

func (b *Backups) due(ctx context.Context, query cqs.Query) ([]uuid.UUID, error) {
	result, err := b.queries.Handle(ctx, query)
	if err != nil {
		return nil, err
	}
	owners, ok := result.([]uuid.UUID)
	if !ok {
		return nil, UnexpectedResultError{result: result}
	}
	return owners, nil
}

func (b *Backups) recover(ctx context.Context, now time.Time) error {
	owners, err := b.due(ctx, app.FindDueRecoveriesQuery{Now: now})
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range owners {
		if _, err := b.commands.Handle(ctx, app.RunRecoveryCmd{OwnerID: id, At: now}); err != nil {
			errs = append(errs, fmt.Errorf("recovery of %s: %w", id, err))
			continue
		}
		b.log.InfoContext(ctx, "Recovery done", "user", id)
	}
	return errors.Join(errs...)
}

func (b *Backups) backUp(ctx context.Context, now time.Time) error {
	owners, err := b.due(ctx, app.FindDueBackupsQuery{Now: now})
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range owners {
		if ctx.Err() != nil {
			break
		}
		events, err := b.commands.Handle(ctx, app.RunBackupCmd{OwnerID: id, At: now})
		if err != nil {
			errs = append(errs, fmt.Errorf("backup of %s: %w", id, err))
			continue
		}
		if len(events) == 0 {
			b.log.InfoContext(ctx, "Backup done", "user", id)
		}
		for _, ev := range events {
			if failed, ok := ev.(app.BackupFailed); ok {
				b.log.ErrorContext(ctx, "Backup failed", "user", id, "reason", failed.Reason, "err", failed.Detail)
			}
		}
	}
	return errors.Join(errs...)
}

func NewBackups(queries cqs.QueryHandler, commands cqs.CommandHandler, interval time.Duration, log *slog.Logger) *Backups {
	return &Backups{queries: queries, commands: commands, interval: interval, log: log}
}
