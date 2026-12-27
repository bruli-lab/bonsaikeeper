package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/claude"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/imaging"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/objectstorage"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/password"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/tracing"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

const serviceName = "bonsai-keeper"

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conf, err := config.New()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error reading config: %s\n", err)
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: conf.LogLevel})).With("service", serviceName)

	tracingProv, err := tracing.InitTracing(ctx, serviceName)
	if err != nil {
		log.ErrorContext(ctx, "Error initializing tracing", "err", err)
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conf.ShutdownTimeout)
		defer cancel()
		if err := tracingProv.Shutdown(shutdownCtx); err != nil {
			log.ErrorContext(ctx, "Error shutting down tracing", "err", err)
		}
	}()

	bundle, err := i18n.NewBundle(conf.DefaultLocale)
	if err != nil {
		log.ErrorContext(ctx, "Error loading translations", "err", err)
		return err
	}

	pool, err := postgres.Connect(ctx, conf.Database.URL())
	if err != nil {
		log.ErrorContext(ctx, "Error connecting to the database", "err", err)
		return err
	}
	defer pool.Close()
	if err = postgres.RunMigrations(ctx, pool, log); err != nil {
		log.ErrorContext(ctx, "Error applying database migrations", "err", err)
		return err
	}

	tracer := otel.Tracer(serviceName)
	users := postgres.NewUserRepository(pool, tracer)
	sessions := postgres.NewSessionRepository(pool, tracer)
	speciesRepo := postgres.NewSpeciesRepository(pool, tracer)
	productRepo := postgres.NewProductRepository(pool, tracer)
	treeRepo := postgres.NewTreeRepository(pool, tracer)
	photoRepo := postgres.NewPhotoRepository(pool, tracer)
	applicationRepo := postgres.NewApplicationRepository(pool, tracer)
	scheduleRepo := postgres.NewScheduleRepository(pool, tracer)
	planRepo := postgres.NewFeedingPlanRepository(pool, tracer)
	problemRepo := postgres.NewProblemRepository(pool, tracer)
	caseRepo := postgres.NewCaseRepository(pool, tracer)
	workRepo := postgres.NewWorkRepository(pool, tracer)
	plannedRepo := postgres.NewPlannedWorkRepository(pool, tracer)
	memoRepo := postgres.NewMemoRepository(pool, tracer)
	doneMemoRepo := postgres.NewDoneMemoRepository(pool, tracer)
	templateRepo := postgres.NewWorkTemplateRepository(pool, tracer)
	ruleRepo := postgres.NewRuleRepository(pool, tracer)
	alertRepo := postgres.NewAlertRepository(pool, tracer)
	dismissedRepo := postgres.NewDismissedAlertRepository(pool, tracer)
	suggestionRepo := postgres.NewDiagnosisSuggestionRepository(pool, tracer)
	hasher := password.NewArgon2Hasher(tracer)
	images := imaging.NewProcessor(conf.PhotoWorkers, tracer)
	storage := objectstorage.New(&conf.Storage, tracer)
	if err = storage.EnsureBucket(ctx); err != nil {
		log.ErrorContext(ctx, "Error preparing the photo storage", "err", err)
		return err
	}

	commandBus := cqs.NewCommandBus()
	commandBus.Subscribe(app.CreateUserCmdName, app.NewCreateUser(users, hasher, conf.Registration, tracer))
	commandBus.Subscribe(app.LogInCmdName, app.NewLogIn(users, sessions, hasher, conf.SessionTTL, tracer))
	commandBus.Subscribe(app.LogOutCmdName, app.NewLogOut(sessions, tracer))
	commandBus.Subscribe(app.UpdateProfileCmdName, app.NewUpdateProfile(users, tracer))
	commandBus.Subscribe(app.ChangePasswordCmdName, app.NewChangePassword(users, sessions, hasher, tracer))
	commandBus.Subscribe(app.CreateSpeciesCmdName, app.NewCreateSpecies(users, speciesRepo, tracer))
	commandBus.Subscribe(app.UpdateSpeciesCmdName, app.NewUpdateSpecies(users, speciesRepo, tracer))
	commandBus.Subscribe(app.DeleteSpeciesCmdName, app.NewDeleteSpecies(users, speciesRepo, tracer))
	commandBus.Subscribe(app.CreateProductCmdName, app.NewCreateProduct(users, productRepo, tracer))
	commandBus.Subscribe(app.UpdateProductCmdName, app.NewUpdateProduct(users, productRepo, tracer))
	commandBus.Subscribe(app.DeleteProductCmdName, app.NewDeleteProduct(users, productRepo, photoRepo, storage, tracer))
	commandBus.Subscribe(app.SelectProductsCmdName, app.NewSelectProducts(productRepo, tracer))
	commandBus.Subscribe(app.CreateTreeCmdName, app.NewCreateTree(users, speciesRepo, treeRepo, tracer))
	commandBus.Subscribe(app.UpdateTreeCmdName, app.NewUpdateTree(users, speciesRepo, treeRepo, tracer))
	commandBus.Subscribe(app.DeleteTreeCmdName, app.NewDeleteTree(treeRepo, tracer))
	commandBus.Subscribe(app.RecoverTreeCmdName, app.NewRecoverTree(treeRepo, tracer))
	commandBus.Subscribe(app.PurgeTreeCmdName, app.NewPurgeTree(treeRepo, photoRepo, storage, tracer))
	commandBus.Subscribe(app.UploadTreePhotoCmdName, app.NewUploadTreePhoto(users, treeRepo, caseRepo, photoRepo, storage, images, tracer))
	commandBus.Subscribe(app.DescribePhotoCmdName, app.NewDescribePhoto(users, photoRepo, tracer))
	commandBus.Subscribe(app.DeletePhotoCmdName, app.NewDeletePhoto(photoRepo, storage, tracer))
	commandBus.Subscribe(app.SetTreeCoverCmdName, app.NewSetTreeCover(treeRepo, photoRepo, tracer))
	commandBus.Subscribe(app.UploadLabelCmdName, app.NewUploadLabel(users, productRepo, photoRepo, storage, images, tracer))
	commandBus.Subscribe(app.DeleteLabelCmdName, app.NewDeleteLabel(users, productRepo, photoRepo, storage, tracer))
	commandBus.Subscribe(app.LogApplicationCmdName, app.NewLogApplication(users, productRepo, treeRepo, applicationRepo, scheduleRepo, tracer))
	commandBus.Subscribe(app.UpdateApplicationCmdName, app.NewUpdateApplication(users, productRepo, applicationRepo, tracer))
	commandBus.Subscribe(app.DeleteApplicationCmdName, app.NewDeleteApplication(applicationRepo, tracer))
	commandBus.Subscribe(app.CreateScheduleCmdName, app.NewCreateSchedule(users, productRepo, treeRepo, caseRepo, scheduleRepo, tracer))
	commandBus.Subscribe(app.UpdateScheduleCmdName, app.NewUpdateSchedule(users, productRepo, treeRepo, caseRepo, scheduleRepo, tracer))
	commandBus.Subscribe(app.DeleteScheduleCmdName, app.NewDeleteSchedule(scheduleRepo, tracer))
	commandBus.Subscribe(app.DoScheduleCmdName, app.NewDoSchedule(users, treeRepo, scheduleRepo, tracer))
	commandBus.Subscribe(app.PostponeScheduleCmdName, app.NewPostponeSchedule(users, scheduleRepo, tracer))
	commandBus.Subscribe(app.SkipScheduleCmdName, app.NewSkipSchedule(users, scheduleRepo, tracer))
	commandBus.Subscribe(app.PauseScheduleCmdName, app.NewPauseSchedule(scheduleRepo, tracer))
	commandBus.Subscribe(app.CreateFeedingPlanCmdName, app.NewCreateFeedingPlan(users, planRepo, tracer))
	commandBus.Subscribe(app.UpdateFeedingPlanCmdName, app.NewUpdateFeedingPlan(users, planRepo, tracer))
	commandBus.Subscribe(app.DeleteFeedingPlanCmdName, app.NewDeleteFeedingPlan(planRepo, tracer))
	commandBus.Subscribe(app.SaveFeedingBottleCmdName, app.NewSaveFeedingBottle(users, productRepo, planRepo, tracer))
	commandBus.Subscribe(app.DoFeedingWeekCmdName, app.NewDoFeedingWeek(users, treeRepo, planRepo, tracer))
	changePlan := app.NewChangeFeedingPlan(users, planRepo, tracer)
	commandBus.Subscribe(app.DeleteFeedingBottleCmdName, changePlan)
	commandBus.Subscribe(app.SkipFeedingWeekCmdName, changePlan)
	commandBus.Subscribe(app.PostponeFeedingWeekCmdName, changePlan)
	commandBus.Subscribe(app.PauseFeedingPlanCmdName, changePlan)
	commandBus.Subscribe(app.UpdateRemindersCmdName, app.NewUpdateReminders(users, tracer))
	commandBus.Subscribe(app.UpdateDosingCmdName, app.NewUpdateDosing(users, tracer))
	commandBus.Subscribe(app.UpdateAlertThresholdsCmdName, app.NewUpdateAlertThresholds(users, tracer))
	commandBus.Subscribe(app.CreateProblemCmdName, app.NewCreateProblem(users, problemRepo, tracer))
	commandBus.Subscribe(app.UpdateProblemCmdName, app.NewUpdateProblem(users, problemRepo, tracer))
	commandBus.Subscribe(app.DeleteProblemCmdName, app.NewDeleteProblem(users, problemRepo, tracer))
	commandBus.Subscribe(app.OpenCaseCmdName, app.NewOpenCase(users, treeRepo, problemRepo, caseRepo, tracer))
	commandBus.Subscribe(app.PlanSpeciesCheckCmdName, app.NewPlanSpeciesCheck(users, treeRepo, caseRepo, memoRepo, tracer))
	commandBus.Subscribe(app.UpdateCaseCmdName, app.NewUpdateCase(users, treeRepo, problemRepo, caseRepo, tracer))
	commandBus.Subscribe(app.DiagnoseCaseCmdName, app.NewDiagnoseCase(users, problemRepo, caseRepo, tracer))
	commandBus.Subscribe(app.SuggestDiagnosisCmdName, app.NewSuggestDiagnosis(&app.SuggestDiagnosisDeps{
		Users: users, Species: speciesRepo, Trees: treeRepo, Problems: problemRepo, Cases: caseRepo, Photos: photoRepo, Storage: storage,
		Suggestions: suggestionRepo, Advisor: diagnosisAdvisor(&conf.Claude, tracer), DailyLimit: conf.Claude.DailyLimit,
	}, tracer))
	commandBus.Subscribe(app.DismissCandidateCmdName, app.NewDismissCandidate(caseRepo, suggestionRepo, tracer))
	commandBus.Subscribe(app.CloseCaseCmdName, app.NewCloseCase(users, caseRepo, tracer))
	commandBus.Subscribe(app.ReopenCaseCmdName, app.NewReopenCase(users, caseRepo, tracer))
	commandBus.Subscribe(app.DeleteCaseCmdName, app.NewDeleteCase(caseRepo, tracer))
	commandBus.Subscribe(app.AddObservationCmdName, app.NewAddObservation(users, caseRepo, tracer))
	commandBus.Subscribe(app.DeleteObservationCmdName, app.NewDeleteObservation(caseRepo, tracer))
	commandBus.Subscribe(app.LogWorkCmdName, app.NewLogWork(users, treeRepo, caseRepo, workRepo, tracer))
	commandBus.Subscribe(app.UpdateWorkCmdName, app.NewUpdateWork(users, workRepo, tracer))
	commandBus.Subscribe(app.DeleteWorkCmdName, app.NewDeleteWork(workRepo, tracer))
	commandBus.Subscribe(app.PlanWorkCmdName, app.NewPlanWork(users, treeRepo, caseRepo, plannedRepo, tracer))
	commandBus.Subscribe(app.PlanFromTemplateCmdName, app.NewPlanFromTemplate(users, treeRepo, speciesRepo, plannedRepo, templateRepo, tracer))
	commandBus.Subscribe(app.AnswerUsualWorksCmdName, app.NewAnswerUsualWorks(users, treeRepo, speciesRepo, plannedRepo, templateRepo, tracer))
	commandBus.Subscribe(app.UpdatePlannedWorkCmdName, app.NewUpdatePlannedWork(users, treeRepo, caseRepo, plannedRepo, tracer))
	commandBus.Subscribe(app.PostponePlannedWorkCmdName, app.NewPostponePlannedWork(users, plannedRepo, tracer))
	commandBus.Subscribe(app.DoPlannedWorkCmdName, app.NewDoPlannedWork(users, plannedRepo, tracer))
	commandBus.Subscribe(app.DeletePlannedWorkCmdName, app.NewDeletePlannedWork(plannedRepo, tracer))
	commandBus.Subscribe(app.CreateMemoCmdName, app.NewCreateMemo(users, treeRepo, caseRepo, memoRepo, tracer))
	commandBus.Subscribe(app.UpdateMemoCmdName, app.NewUpdateMemo(users, treeRepo, caseRepo, memoRepo, tracer))
	commandBus.Subscribe(app.PostponeMemoCmdName, app.NewPostponeMemo(users, memoRepo, tracer))
	commandBus.Subscribe(app.DoMemoCmdName, app.NewDoMemo(users, memoRepo, tracer))
	commandBus.Subscribe(app.DeleteMemoCmdName, app.NewDeleteMemo(memoRepo, tracer))
	commandBus.Subscribe(app.DeleteDoneMemoCmdName, app.NewDeleteDoneMemo(doneMemoRepo, tracer))
	commandBus.Subscribe(app.CreateRuleCmdName, app.NewCreateRule(productRepo, problemRepo, ruleRepo, tracer))
	commandBus.Subscribe(app.UpdateRuleCmdName, app.NewUpdateRule(productRepo, problemRepo, ruleRepo, tracer))
	commandBus.Subscribe(app.DeleteRuleCmdName, app.NewDeleteRule(ruleRepo, tracer))
	commandBus.Subscribe(app.DismissAlertCmdName, app.NewDismissAlert(users, alertRepo, dismissedRepo, tracer))
	commandBus.Subscribe(app.RestoreAlertCmdName, app.NewRestoreAlert(dismissedRepo, tracer))

	queryBus := cqs.NewQueryBus()
	queryBus.Subscribe(app.SetupRequiredQueryName, app.NewSetupRequired(users, tracer))
	queryBus.Subscribe(app.FindSessionUserQueryName, app.NewFindSessionUser(users, sessions, tracer))
	queryBus.Subscribe(app.ListSpeciesQueryName, app.NewListSpecies(speciesRepo, treeRepo, tracer))
	queryBus.Subscribe(app.FindSpeciesQueryName, app.NewFindSpecies(speciesRepo, tracer))
	queryBus.Subscribe(app.ListProductsQueryName, app.NewListProducts(users, productRepo, tracer))
	queryBus.Subscribe(app.FindProductQueryName, app.NewFindProduct(users, productRepo, photoRepo, tracer))
	queryBus.Subscribe(app.ListTreesQueryName, app.NewListTrees(speciesRepo, treeRepo, photoRepo, tracer))
	queryBus.Subscribe(app.FindTreeQueryName, app.NewFindTree(speciesRepo, treeRepo, photoRepo, tracer))
	queryBus.Subscribe(app.ListTreePhotosQueryName, app.NewListTreePhotos(treeRepo, photoRepo, tracer))
	queryBus.Subscribe(app.ReadPhotoQueryName, app.NewReadPhoto(productRepo, photoRepo, storage, tracer))
	queryBus.Subscribe(app.ListApplicationsQueryName, app.NewListApplications(speciesRepo, productRepo, treeRepo, applicationRepo, tracer))
	queryBus.Subscribe(app.DashboardQueryName, app.NewDashboard(speciesRepo, productRepo, treeRepo, applicationRepo, photoRepo, tracer))
	queryBus.Subscribe(app.FindApplicationQueryName, app.NewFindApplication(speciesRepo, productRepo, treeRepo, applicationRepo, tracer))
	queryBus.Subscribe(app.ListSchedulesQueryName, app.NewListSchedules(speciesRepo, productRepo, treeRepo, scheduleRepo, tracer))
	queryBus.Subscribe(app.AgendaCalendarQueryName, app.NewAgendaCalendar(
		speciesRepo, productRepo, treeRepo, applicationRepo, scheduleRepo, workRepo, plannedRepo, memoRepo, doneMemoRepo, planRepo, tracer,
	))
	queryBus.Subscribe(app.ListFeedingPlansQueryName, app.NewListFeedingPlans(speciesRepo, productRepo, treeRepo, planRepo, tracer))
	queryBus.Subscribe(app.FindFeedingPlanQueryName, app.NewFindFeedingPlan(users, speciesRepo, productRepo, treeRepo, planRepo, tracer))
	queryBus.Subscribe(app.ListWorksQueryName, app.NewListWorks(treeRepo, workRepo, tracer))
	queryBus.Subscribe(app.FindWorkQueryName, app.NewFindWork(treeRepo, workRepo, tracer))
	queryBus.Subscribe(app.FindWorkTemplateQueryName, app.NewFindWorkTemplate(templateRepo, tracer))
	queryBus.Subscribe(app.ListPlannedWorksQueryName, app.NewListPlannedWorks(treeRepo, plannedRepo, tracer))
	queryBus.Subscribe(app.ListWorkTemplatesQueryName, app.NewListWorkTemplates(users, treeRepo, speciesRepo, plannedRepo, templateRepo, tracer))
	queryBus.Subscribe(app.FindPlannedWorkQueryName, app.NewFindPlannedWork(treeRepo, plannedRepo, tracer))
	queryBus.Subscribe(app.ListMemosQueryName, app.NewListMemos(treeRepo, memoRepo, tracer))
	queryBus.Subscribe(app.FindMemoQueryName, app.NewFindMemo(treeRepo, memoRepo, tracer))
	queryBus.Subscribe(app.ListDoneMemosQueryName, app.NewListDoneMemos(treeRepo, doneMemoRepo, tracer))
	queryBus.Subscribe(app.ListRulesQueryName, app.NewListRules(speciesRepo, productRepo, treeRepo, problemRepo, ruleRepo, tracer))
	queryBus.Subscribe(app.FindRuleQueryName, app.NewFindRule(speciesRepo, productRepo, treeRepo, problemRepo, ruleRepo, tracer))
	queryBus.Subscribe(app.ReplacedSchedulesQueryName, app.NewReplacedSchedules(speciesRepo, productRepo, treeRepo, scheduleRepo, tracer))
	queryBus.Subscribe(app.ApplicationAdviceQueryName, app.NewApplicationAdvice(&app.ApplicationAdviceDeps{
		Users: users, Species: speciesRepo, Products: productRepo, Trees: treeRepo, Applications: applicationRepo, Schedules: scheduleRepo,
	}, tracer))
	queryBus.Subscribe(app.ListAlertsQueryName, app.NewListAlerts(users, alertRepo, dismissedRepo, tracer))
	queryBus.Subscribe(app.CountAlertsQueryName, app.NewCountAlerts(users, alertRepo, dismissedRepo, tracer))
	queryBus.Subscribe(app.FindScheduleQueryName, app.NewFindSchedule(speciesRepo, productRepo, treeRepo, scheduleRepo, tracer))
	queryBus.Subscribe(app.ListProblemsQueryName, app.NewListProblems(users, problemRepo, tracer))
	queryBus.Subscribe(app.FindProblemQueryName, app.NewFindProblem(users, problemRepo, tracer))
	queryBus.Subscribe(app.ListCasesQueryName, app.NewListCases(users, speciesRepo, treeRepo, problemRepo, caseRepo, tracer))
	queryBus.Subscribe(app.FindCaseQueryName, app.NewFindCase(users, speciesRepo, treeRepo, problemRepo, caseRepo, photoRepo, suggestionRepo, tracer))
	queryBus.Subscribe(app.CaseAdviceQueryName, app.NewCaseAdvice(&app.CaseAdviceDeps{
		Users: users, Species: speciesRepo, Products: productRepo, Trees: treeRepo, Cases: caseRepo, Applications: applicationRepo,
		Schedules: scheduleRepo, Memos: memoRepo, DoneMemos: doneMemoRepo,
	}, tracer))
	queryBus.Subscribe(app.ProblemKnowledgeQueryName, app.NewProblemKnowledge(
		users, speciesRepo, productRepo, treeRepo, problemRepo, caseRepo, applicationRepo, tracer,
	))

	queryBus.Subscribe(app.ExportQueryName, app.NewExport(productRepo, treeRepo, photoRepo, postgres.NewExportReader(pool, tracer), tracer))

	workers := &reminderWorkers{commands: commandBus, queries: queryBus}
	if conf.Ntfy.Enabled() {
		if err = workers.build(&reminderDeps{
			conf: conf, bundle: bundle, log: log, tracer: tracer, users: users, species: speciesRepo, products: productRepo, trees: treeRepo,
			schedules: scheduleRepo, planned: plannedRepo, memos: memoRepo, plans: planRepo,
			failures: postgres.NewReminderFailureRepository(pool, tracer),
		}); err != nil {
			log.ErrorContext(ctx, "Error initializing reminders", "err", err)
			return err
		}
	}
	stopBackups, err := startBackups(ctx, &backupDeps{
		conf: conf, bundle: bundle, log: log, tracer: tracer, commands: commandBus, queries: queryBus, publisher: workers.publisher,
		trees: treeRepo, images: images, recovery: postgres.NewRecoveryRepository(pool, tracer),
		run: app.RunBackupDeps{
			Users: users, Photos: photoRepo, Storage: storage, Tables: postgres.NewExportReader(pool, tracer),
			Backups: postgres.NewBackupRepository(pool, tracer), Stores: objectstorage.NewBackupStores(tracer),
		},
	})
	if err != nil {
		log.ErrorContext(ctx, "Error initializing backups", "err", err)
		return err
	}
	defer stopBackups()
	stopWorkers := workers.start(ctx, log)
	defer stopWorkers()

	handler, err := web.NewHandler(&web.Options{
		Bundle:              bundle,
		Readiness:           pool,
		Commands:            commandBus,
		Queries:             queryBus,
		CookieSecure:        conf.CookieSecure,
		SessionTTL:          conf.SessionTTL,
		DefaultTimezone:     conf.DefaultTimezone,
		RegistrationEnabled: conf.Registration,
		RemindersEnabled:    conf.Ntfy.Enabled(),
		BackupsEnabled:      conf.Backup.Enabled(),
		DiagnosisEnabled:    conf.Claude.Enabled(),
		DiagnosisTimeout:    conf.Claude.Timeout,
		ClientIPHeader:      conf.ClientIPHeader,
		Log:                 log,
	})
	if err != nil {
		log.ErrorContext(ctx, "Error building the web handler", "err", err)
		return err
	}
	return serve(ctx, log, conf, handler)
}

func diagnosisAdvisor(conf *config.Claude, tracer trace.Tracer) app.DiagnosisAdvisor {
	if !conf.Enabled() {
		return nil
	}
	return claude.NewAdvisor(&claude.Config{
		APIKey: conf.APIKey, BaseURL: conf.BaseURL, Model: conf.Model, Effort: conf.Effort, Timeout: conf.Timeout,
	}, tracer)
}

func serve(ctx context.Context, log *slog.Logger, conf *config.Config, handler http.Handler) error {
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", conf.ServerHost)
	if err != nil {
		log.ErrorContext(ctx, "Error starting server", "err", err)
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	serverErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()
	log.InfoContext(ctx, "Server started", "host", conf.ServerHost)

	select {
	case err = <-serverErr:
		log.ErrorContext(ctx, "Error running server", "err", err)
		return err
	case <-ctx.Done():
		log.InfoContext(ctx, "Shutdown signal received")
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conf.ShutdownTimeout)
	defer cancel()
	if err = srv.Shutdown(shutdownCtx); err != nil {
		log.ErrorContext(ctx, "Error shutting down server", "err", err)
		return err
	}
	return nil
}
