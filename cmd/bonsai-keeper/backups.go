package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/scheduler"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/secretbox"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"go.opentelemetry.io/otel/trace"
)

type backupDeps struct {
	conf      *config.Config
	bundle    *i18n.Bundle
	log       *slog.Logger
	tracer    trace.Tracer
	commands  cqs.CommandBus
	queries   cqs.QueryBus
	publisher listener.ReminderPublisher
	run       app.RunBackupDeps
}

func startBackups(ctx context.Context, d *backupDeps) (func(), error) {
	if !d.conf.Backup.Enabled() {
		d.log.InfoContext(ctx, "Backups disabled: BACKUP_SECRET_KEY is not set")
		return func() {}, nil
	}
	key, err := d.conf.Backup.Key()
	if err != nil {
		return nil, err
	}
	box, err := secretbox.New(key)
	if err != nil {
		return nil, err
	}
	d.run.Box = box
	backups, own := d.run.Backups, app.BackupPlace{Endpoint: d.conf.Storage.Endpoint, Bucket: d.conf.Storage.Bucket}
	var run cqs.CommandHandler = app.NewRunBackup(&d.run, d.tracer)
	if d.publisher != nil {
		eventBus := event.NewBus()
		eventBus.Subscribe(app.BackupFailedEventName, listener.NewPublishBackupFailure(d.publisher, d.bundle, d.conf.PublicURL, d.tracer))
		run = cqs.NewCommandHandlerEventBusMiddleware(&eventBus, d.tracer)(run)
	}
	d.commands.Subscribe(app.RunBackupCmdName, run)
	d.commands.Subscribe(app.SaveBackupCmdName, app.NewSaveBackup(backups, box, own, d.tracer))
	d.commands.Subscribe(app.TestBackupCmdName, app.NewTestBackup(backups, box, d.run.Stores, own, d.tracer))
	d.commands.Subscribe(app.RequestBackupCmdName, app.NewRequestBackup(backups, d.tracer))
	d.commands.Subscribe(app.DeleteBackupCmdName, app.NewDeleteBackup(backups, d.tracer))
	d.queries.Subscribe(app.FindBackupQueryName, app.NewFindBackup(d.run.Users, backups, d.tracer))
	d.queries.Subscribe(app.FindDueBackupsQueryName, app.NewFindDueBackups(d.run.Users, backups, d.tracer))
	worker := scheduler.NewBackups(d.queries, d.commands, d.conf.Backup.Tick, d.log)
	workerCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { worker.Run(workerCtx) })
	d.log.InfoContext(ctx, "Backups started")
	return func() {
		cancel()
		wg.Wait()
	}, nil
}
