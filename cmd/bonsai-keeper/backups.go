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
	trees     app.TreeRepository
	images    app.ImageProcessor
	recovery  app.RecoveryRepository
}

func subscribeRecovery(d *backupDeps) {
	deps := app.RecoveryDeps{
		Users: d.run.Users, Backups: d.run.Backups, Recoveries: d.recovery, Tables: d.run.Tables, Box: d.run.Box, Stores: d.run.Stores,
	}
	d.commands.Subscribe(app.RequestRecoveryCmdName, app.NewRequestRecovery(d.run.Users, d.recovery, d.tracer))
	d.commands.Subscribe(app.RunRecoveryCmdName, app.NewRunRecovery(&app.RunRecoveryDeps{
		RecoveryDeps: deps, Photos: d.run.Photos, Storage: d.run.Storage, Images: d.images,
	}, d.tracer))
	d.queries.Subscribe(app.ListCopiesQueryName, app.NewListCopies(&deps, d.tracer))
	d.queries.Subscribe(app.FindCopyQueryName, app.NewFindCopy(&deps, d.tracer))
	d.queries.Subscribe(app.FindDueRecoveriesQueryName, app.NewFindDueRecoveries(d.recovery, d.tracer))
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
	d.queries.Subscribe(app.FindBackupQueryName, app.NewFindBackup(d.run.Users, d.trees, backups, d.recovery, d.tracer))
	d.queries.Subscribe(app.FindDueBackupsQueryName, app.NewFindDueBackups(d.run.Users, d.trees, backups, d.tracer))
	subscribeRecovery(d)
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
