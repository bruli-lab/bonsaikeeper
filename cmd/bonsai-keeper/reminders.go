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
	memos     *postgres.MemoRepository
	plans     *postgres.FeedingPlanRepository
	failures  *postgres.ReminderFailureRepository
}

type reminderWorkers struct {
	commands  cqs.CommandBus
	queries   cqs.QueryBus
	scheduler *scheduler.Scheduler
	publisher listener.ReminderPublisher
}

func (w *reminderWorkers) build(d *reminderDeps) error {
	opts := &ntfy.Options{URL: d.conf.Ntfy.URL, User: d.conf.Ntfy.User, Password: d.conf.Ntfy.Password}
	ntfyPublisher, err := ntfy.NewPublisher(opts, d.tracer)
	if err != nil {
		return err
	}
	w.commands.Subscribe(app.RecordReminderFailureCmdName, app.NewRecordReminderFailure(d.failures, d.tracer))
	w.commands.Subscribe(app.ClearReminderFailureCmdName, app.NewClearReminderFailure(d.failures, d.tracer))
	publisher := listener.NewTrackFailures(ntfyPublisher, w.commands, d.tracer)
	w.publisher = publisher
	eventBus := event.NewBus()
	eventBus.Subscribe(app.ReminderDueEventName, listener.NewPublishReminder(publisher, d.bundle, d.conf.PublicURL, d.tracer))
	eventBus.Subscribe(app.WorkReminderDueEventName, listener.NewPublishWorkReminder(publisher, d.bundle, d.conf.PublicURL, d.tracer))
	eventBus.Subscribe(app.MemoReminderDueEventName, listener.NewPublishMemoReminder(publisher, d.bundle, d.conf.PublicURL, d.tracer))
	eventBus.Subscribe(app.FeedingReminderDueEventName, listener.NewPublishFeedingReminder(publisher, d.bundle, d.conf.PublicURL, d.tracer))
	withEvents := cqs.NewCommandHandlerEventBusMiddleware(&eventBus, d.tracer)
	w.commands.Subscribe(app.SendReminderCmdName, withEvents(app.NewSendReminder(d.users, d.species, d.products, d.trees, d.schedules, d.tracer)))
	w.commands.Subscribe(app.MarkReminderSentCmdName, app.NewMarkReminderSent(d.schedules, d.tracer))
	w.commands.Subscribe(app.SendWorkReminderCmdName, withEvents(app.NewSendWorkReminder(d.users, d.trees, d.planned, d.tracer)))
	w.commands.Subscribe(app.MarkWorkReminderSentCmdName, app.NewMarkWorkReminderSent(d.planned, d.tracer))
	w.commands.Subscribe(app.SendMemoReminderCmdName, withEvents(app.NewSendMemoReminder(d.users, d.trees, d.memos, d.tracer)))
	w.commands.Subscribe(app.MarkMemoReminderSentCmdName, app.NewMarkMemoReminderSent(d.memos, d.tracer))
	w.commands.Subscribe(
		app.SendFeedingReminderCmdName, withEvents(app.NewSendFeedingReminder(d.users, d.species, d.products, d.trees, d.plans, d.tracer)),
	)
	w.commands.Subscribe(app.MarkFeedingReminderSentCmdName, app.NewMarkFeedingReminderSent(d.plans, d.tracer))
	w.queries.Subscribe(app.FindDueRemindersQueryName, app.NewFindDueReminders(d.users, d.schedules, d.tracer))
	w.queries.Subscribe(app.FindDueWorkRemindersQueryName, app.NewFindDueWorkReminders(d.users, d.planned, d.tracer))
	w.queries.Subscribe(app.FindDueMemoRemindersQueryName, app.NewFindDueMemoReminders(d.users, d.memos, d.tracer))
	w.queries.Subscribe(app.FindDueFeedingRemindersQueryName, app.NewFindDueFeedingReminders(d.users, d.plans, d.tracer))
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
	wg.Go(func() { w.scheduler.Run(workersCtx) })
	log.InfoContext(ctx, "Reminders started")
	return func() {
		cancel()
		wg.Wait()
	}
}
