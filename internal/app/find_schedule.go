package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	FindScheduleQueryName = "find_schedule"
	UpcomingDates         = 8
	upcomingDays          = 3 * 366
)

type FindScheduleQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Locale  string
}

func (FindScheduleQuery) Name() string {
	return FindScheduleQueryName
}

type FindSchedule struct {
	reader scheduleReader
	tracer trace.Tracer
}

func (f *FindSchedule) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindSchedule")
	defer span.End()
	q, ok := query.(FindScheduleQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindScheduleQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("schedule.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	s, err := findOwnSchedule(ctx, f.reader.schedules, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := f.reader.load(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	v := names.scheduleView(s)
	for _, d := range s.Occurrences(s.DueOn().AddDays(upcomingDays), UpcomingDates) {
		v.Upcoming = append(v.Upcoming, d.String())
	}
	span.SetStatus(codes.Ok, "schedule found")
	return v, nil
}

func NewFindSchedule(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, schedules ScheduleRepository, tracer trace.Tracer,
) *FindSchedule {
	return &FindSchedule{
		reader: scheduleReader{names: applicationReader{species: speciesRepo, products: products, trees: trees}, schedules: schedules}, tracer: tracer,
	}
}
