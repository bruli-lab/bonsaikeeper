package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const LogApplicationCmdName = "log_application"

type LogApplicationCmd struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Input      ApplicationInput
	SpeciesIDs []uuid.UUID
	TreeIDs    []uuid.UUID
	ReplacesID uuid.UUID
	SkipIDs    []uuid.UUID
	At         time.Time
}

func (LogApplicationCmd) Name() string {
	return LogApplicationCmdName
}

type LogApplication struct {
	writer    applicationWriter
	trees     TreeRepository
	schedules ScheduleRepository
	tracer    trace.Tracer
}

func (l *LogApplication) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := l.tracer.Start(ctx, "LogApplication")
	defer span.End()
	co, ok := cmd.(LogApplicationCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(LogApplicationCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("application.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if len(co.SpeciesIDs) == 0 && co.TreeIDs == nil {
		return nil, recordError(span, care.ErrInvalidSpecies)
	}
	details, now, err := l.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	trees, err := l.trees.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	treeIDs, speciesIDs, err := co.targets(trees)
	if err != nil {
		return nil, recordError(span, err)
	}
	a, err := care.New(co.ID, co.OwnerID, &details, speciesIDs, treeIDs, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	skipped, err := l.skip(ctx, &co, a, trees, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = l.writer.applications.Add(ctx, a, skipped...); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("trees.count", len(treeIDs)), attribute.Int("schedules.skipped", len(skipped)))
	span.SetStatus(codes.Ok, "application logged")
	return nil, nil
}

func (l *LogApplication) skip(ctx context.Context, co *LogApplicationCmd, a *care.Application, trees []*tree.Tree, now time.Time) ([]SkippedSchedule, error) {
	skipped := make([]SkippedSchedule, 0, len(co.SkipIDs))
	for _, id := range co.SkipIDs {
		if slices.ContainsFunc(skipped, func(s SkippedSchedule) bool { return s.Schedule.ID() == id }) {
			continue
		}
		s, err := findOwnSchedule(ctx, l.schedules, id, co.OwnerID)
		if errors.Is(err, care.ErrScheduleNotFound) {
			return nil, care.ErrCannotSkip
		}
		if err != nil {
			return nil, err
		}
		on := a.Details().AppliedOn
		shared, left := replacedTrees(trees, s, a.TreeIDs())
		if !s.ReplaceableOn(co.ReplacesID, on) || len(shared) == 0 || len(left) > 0 {
			return nil, care.ErrCannotSkip
		}
		finished, err := s.Skip(on, now)
		if err != nil {
			return nil, err
		}
		skipped = append(skipped, SkippedSchedule{Schedule: s, Finished: finished})
	}
	return skipped, nil
}

func (c *LogApplicationCmd) targets(trees []*tree.Tree) (treeIDs, speciesIDs []uuid.UUID, err error) {
	if c.TreeIDs == nil {
		treeIDs, speciesIDs = activeTreesOf(trees, c.SpeciesIDs)
		if len(treeIDs) == 0 {
			return nil, nil, care.ErrNoTrees
		}
		return treeIDs, speciesIDs, nil
	}
	for _, id := range c.TreeIDs {
		at := slices.IndexFunc(trees, func(t *tree.Tree) bool { return t.ID() == id && t.IsActive() })
		if at < 0 {
			return nil, nil, care.ErrInvalidTrees
		}
		treeIDs, speciesIDs = append(treeIDs, id), append(speciesIDs, trees[at].Details().SpeciesID)
	}
	if len(treeIDs) == 0 {
		return nil, nil, care.ErrInvalidTrees
	}
	return treeIDs, speciesIDs, nil
}

func NewLogApplication(
	users UserRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, schedules ScheduleRepository, tracer trace.Tracer,
) *LogApplication {
	return &LogApplication{writer: applicationWriter{users: users, products: products, applications: applications}, trees: trees, schedules: schedules, tracer: tracer}
}
