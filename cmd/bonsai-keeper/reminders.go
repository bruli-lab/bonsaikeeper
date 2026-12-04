package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/ntfy"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/scheduler"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"go.opentelemetry.io/otel/trace"
)

type reminderDeps struct {
	conf      *config.Config
	bundle    *i18n.Bundle
	log       *slog.Logger
	tracer    trace.Tracer
	users     *postgres.UserRepository
	species   *postgres.SpeciesRepository
	products  *postgres.ProductRepository
	trees     *postgres.TreeRepository
	schedules *postgres.ScheduleRepository
	planned   *postgres.PlannedWorkRepository
}

type reminderWorkers struct {
	commands   cqs.CommandBus
	queries    cqs.QueryBus
	subscriber *ntfy.Subscriber
	scheduler  *scheduler.Scheduler
}

func (w *reminderWorkers) build(d *reminderDeps) error {
	opts := &ntfy.Options{
		URL: d.conf.Ntfy.URL, PublicURL: d.conf.Ntfy.PublicURL, User: d.conf.Ntfy.User, Password: d.conf.Ntfy.Password, ActionToken: d.conf.Ntfy.ActionToken,
		ActionsTopic: d.conf.Ntfy.ActionsTopic,
	}
	publisher, err := ntfy.NewPublisher(opts, d.tracer)
	if err != nil {
		return err
	}
	eventBus := event.NewBus()
	eventBus.Subscribe(app.ReminderDueEventName, listener.NewPublishReminder(publisher, d.bundle, d.conf.PublicURL, d.tracer))
	eventBus.Subscribe(app.WorkReminderDueEventName, listener.NewPublishWorkReminder(publisher, d.bundle, d.conf.PublicURL, d.tracer))
	withEvents := cqs.NewCommandHandlerEventBusMiddleware(&eventBus, d.tracer)
	w.commands.Subscribe(app.SendReminderCmdName, withEvents(app.NewSendReminder(d.users, d.species, d.products, d.trees, d.schedules, d.tracer)))
	w.commands.Subscribe(app.MarkReminderSentCmdName, app.NewMarkReminderSent(d.schedules, d.tracer))
	w.commands.Subscribe(app.SendWorkReminderCmdName, withEvents(app.NewSendWorkReminder(d.users, d.trees, d.planned, d.tracer)))
	w.commands.Subscribe(app.MarkWorkReminderSentCmdName, app.NewMarkWorkReminderSent(d.planned, d.tracer))
	w.queries.Subscribe(app.FindDueRemindersQueryName, app.NewFindDueReminders(d.users, d.schedules, d.tracer))
	w.queries.Subscribe(app.FindDueWorkRemindersQueryName, app.NewFindDueWorkReminders(d.users, d.planned, d.tracer))
	if w.subscriber, err = ntfy.NewSubscriber(opts, w.commands, d.tracer, d.log); err != nil {
		return err
	}
	w.scheduler = scheduler.New(w.queries, w.commands, d.conf.ReminderTick, d.conf.ReminderTimeout, d.log)
	return nil
}

func (w *reminderWorkers) start(ctx context.Context, log *slog.Logger) func() {
	if w.scheduler == nil {
		log.InfoContext(ctx, "Reminders disabled: NTFY_URL is not set")
		return func() {}
	}
	workersCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { w.subscriber.Run(workersCtx) })
	wg.Go(func() { w.scheduler.Run(workersCtx) })
	log.InfoContext(ctx, "Reminders started")
	return func() {
		cancel()
		wg.Wait()
	}
}
