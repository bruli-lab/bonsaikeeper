package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ReplacedSchedulesQueryName = "replaced_schedules"

type ReplacedSchedulesQuery struct {
	OwnerID   uuid.UUID
	Locale    string
	ProductID uuid.UUID
	TreeIDs   []uuid.UUID
	On        string
}

func (ReplacedSchedulesQuery) Name() string {
	return ReplacedSchedulesQueryName
}

type ReplacedScheduleView struct {
	ID       uuid.UUID
	Products ProductDoses
	DueOn    string
	Once     bool
	Trees    []NamedRef
	Left     []NamedRef
}

type ReplacedSchedules struct {
	reader scheduleReader
	tracer trace.Tracer
}

func (h *ReplacedSchedules) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := h.tracer.Start(ctx, "ReplacedSchedules")
	defer span.End()
	q, ok := query.(ReplacedSchedulesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ReplacedSchedulesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("product.id", q.ProductID.String()))
	on, err := care.ParseDate(q.On)
	if err != nil {
		return nil, recordError(span, err)
	}
	schedules, err := h.reader.schedules.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	schedules = slices.DeleteFunc(slices.Clone(schedules), func(s *care.Schedule) bool { return !s.ReplaceableOn(q.ProductID, on) })
	if len(schedules) == 0 {
		span.SetStatus(codes.Ok, "nothing to replace")
		return []ReplacedScheduleView{}, nil
	}
	names, err := h.reader.load(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]ReplacedScheduleView, 0, len(schedules))
	for _, s := range schedules {
		shared, left := replacedTrees(names.all, s, q.TreeIDs)
		if len(shared) == 0 {
			continue
		}
		views = append(views, ReplacedScheduleView{
			ID: s.ID(), Products: names.productViews(s.Plan().Products), DueOn: s.DueOn().String(), Once: s.Repeat().IsOnce(),
			Trees: names.refs(append(shared, left...), names.trees), Left: names.refs(left, names.trees),
		})
	}
	span.SetAttributes(attribute.Int("schedules.count", len(views)))
	span.SetStatus(codes.Ok, "replaced schedules found")
	return views, nil
}

func replacedTrees(trees []*tree.Tree, s *care.Schedule, treated []uuid.UUID) (shared, left []uuid.UUID) {
	targets, _ := targetTrees(trees, s)
	for _, id := range targets {
		if slices.Contains(treated, id) {
			shared = append(shared, id)
			continue
		}
		left = append(left, id)
	}
	return shared, left
}

func NewReplacedSchedules(
	species SpeciesRepository, products ProductRepository, trees TreeRepository, schedules ScheduleRepository, tracer trace.Tracer,
) *ReplacedSchedules {
	return &ReplacedSchedules{reader: scheduleReader{names: applicationReader{species: species, products: products, trees: trees}, schedules: schedules}, tracer: tracer}
}
