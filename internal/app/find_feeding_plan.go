package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindFeedingPlanQueryName = "find_feeding_plan"

type FindFeedingPlanQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Locale  string
	Year    int
	At      time.Time
}

func (FindFeedingPlanQuery) Name() string {
	return FindFeedingPlanQueryName
}

type FindFeedingPlan struct {
	users  UserRepository
	reader planReader
	tracer trace.Tracer
}

func (f *FindFeedingPlan) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindFeedingPlan")
	defer span.End()
	q, ok := query.(FindFeedingPlanQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindFeedingPlanQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	p, err := findOwnPlan(ctx, f.reader.plans, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := f.reader.names.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	year := q.Year
	if year == 0 {
		now, err := ownerNow(ctx, f.users, q.OwnerID, q.At)
		if err != nil {
			return nil, recordError(span, err)
		}
		year = defaultPlanYear(p, care.DateOf(now))
	}
	if year < care.WeekOf(p.StartOn()).Year || year > care.WeekOf(p.StartOn()).Year+maxPlanYears {
		return nil, recordError(span, care.ErrInvalidWeek)
	}
	span.SetAttributes(attribute.Int("plan.year", year))
	span.SetStatus(codes.Ok, "feeding plan found")
	return names.planView(p, year), nil
}

func NewFindFeedingPlan(
	users UserRepository, speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, plans FeedingPlanRepository, tracer trace.Tracer,
) *FindFeedingPlan {
	return &FindFeedingPlan{users: users, reader: planReader{names: applicationReader{species: speciesRepo, products: products, trees: trees}, plans: plans}, tracer: tracer}
}
