package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DoFeedingWeekCmdName = "do_feeding_week"

type DoFeedingWeekCmd struct {
	PlanID        uuid.UUID
	OwnerID       uuid.UUID
	Year          int
	Week          int
	ApplicationID uuid.UUID
	DoneOn        string
	TreeIDs       []uuid.UUID
	At            time.Time
}

func (DoFeedingWeekCmd) Name() string {
	return DoFeedingWeekCmdName
}

type DoFeedingWeek struct {
	users  UserRepository
	trees  TreeRepository
	plans  FeedingPlanRepository
	tracer trace.Tracer
}

func (d *DoFeedingWeek) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DoFeedingWeek")
	defer span.End()
	co, ok := cmd.(DoFeedingWeekCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DoFeedingWeekCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("plan.id", co.PlanID.String()), attribute.String("user.id", co.OwnerID.String()),
		attribute.Int("plan.year", co.Year), attribute.Int("plan.week", co.Week),
	)
	p, err := findOwnPlan(ctx, d.plans, co.PlanID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, d.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	doneOn := care.DateOf(now)
	if co.DoneOn != "" {
		if doneOn, err = care.ParseDate(co.DoneOn); err != nil {
			return nil, recordError(span, err)
		}
	}
	week := care.YearWeek{Year: co.Year, Week: co.Week}
	details, err := p.Details(week, doneOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	trees, err := d.trees.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	treeIDs, speciesIDs := allActiveTrees(trees)
	if len(treeIDs) == 0 {
		return nil, recordError(span, care.ErrNoTrees)
	}
	a, err := care.New(co.ApplicationID, co.OwnerID, &details, speciesIDs, treeIDs, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if co.TreeIDs != nil {
		if err = a.KeepTrees(co.TreeIDs, now); err != nil {
			return nil, recordError(span, err)
		}
	}
	if err = p.Do(week, a.ID(), now); err != nil {
		return nil, recordError(span, err)
	}
	if err = d.plans.Complete(ctx, p, a); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("trees.count", len(a.TreeIDs())), attribute.Bool("plan.paused", p.Paused()))
	span.SetStatus(codes.Ok, "feeding week done")
	return nil, nil
}

func NewDoFeedingWeek(users UserRepository, trees TreeRepository, plans FeedingPlanRepository, tracer trace.Tracer) *DoFeedingWeek {
	return &DoFeedingWeek{users: users, trees: trees, plans: plans, tracer: tracer}
}
