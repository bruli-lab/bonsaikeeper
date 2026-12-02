package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListSchedulesQueryName = "list_schedules"

type ListSchedulesQuery struct {
	OwnerID   uuid.UUID
	Locale    string
	ProductID uuid.UUID
	SpeciesID uuid.UUID
	CaseID    uuid.UUID
	TreeID    uuid.UUID
}

func (ListSchedulesQuery) Name() string {
	return ListSchedulesQueryName
}

type ListSchedules struct {
	reader scheduleReader
	tracer trace.Tracer
}

func (l *ListSchedules) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListSchedules")
	defer span.End()
	q, ok := query.(ListSchedulesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListSchedulesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("locale", q.Locale))
	schedules, err := l.reader.schedules.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := l.reader.load(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]ScheduleView, 0, len(schedules))
	for _, s := range schedules {
		if (q.ProductID != uuid.Nil && !slices.Contains(care.ProductIDs(s.Plan().Products), q.ProductID)) ||
			(q.SpeciesID != uuid.Nil && !slices.Contains(s.SpeciesIDs(), q.SpeciesID)) ||
			(q.CaseID != uuid.Nil && s.CaseID() != q.CaseID) ||
			(q.TreeID != uuid.Nil && s.IsStep() && !slices.Contains(s.TreeIDs(), q.TreeID)) {
			continue
		}
		views = append(views, names.scheduleView(s))
	}
	names.sortSchedules(views)
	span.SetAttributes(attribute.Int("schedules.count", len(views)))
	span.SetStatus(codes.Ok, "schedules listed")
	return views, nil
}

func NewListSchedules(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, schedules ScheduleRepository, tracer trace.Tracer,
) *ListSchedules {
	return &ListSchedules{
		reader: scheduleReader{names: applicationReader{species: speciesRepo, products: products, trees: trees}, schedules: schedules}, tracer: tracer,
	}
}
