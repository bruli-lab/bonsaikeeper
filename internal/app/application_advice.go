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

const ApplicationAdviceQueryName = "application_advice"

type ApplicationAdviceQuery struct {
	OwnerID    uuid.UUID
	Locale     string
	ProductIDs []uuid.UUID
	Method     string
	TreeIDs    []uuid.UUID
	On         string
	At         time.Time
}

func (ApplicationAdviceQuery) Name() string {
	return ApplicationAdviceQueryName
}

type ApplicationAdviceView struct {
	Clashes []ClashView
	Years   []YearCountView
}

type ApplicationAdviceDeps struct {
	Users        UserRepository
	Species      SpeciesRepository
	Products     ProductRepository
	Trees        TreeRepository
	Applications ApplicationRepository
	Schedules    ScheduleRepository
}

type ApplicationAdvice struct {
	deps   ApplicationAdviceDeps
	tracer trace.Tracer
}

func (a *ApplicationAdvice) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := a.tracer.Start(ctx, "ApplicationAdvice")
	defer span.End()
	q, ok := query.(ApplicationAdviceQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ApplicationAdviceQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.Int("trees.count", len(q.TreeIDs)))
	on, err := care.ParseDate(q.On)
	if err != nil {
		return nil, recordError(span, err)
	}
	method, err := care.ParseMethod(q.Method)
	if err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, a.deps.Users, q.OwnerID, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	reader := applicationReader{species: a.deps.Species, products: a.deps.Products, trees: a.deps.Trees}
	names, err := reader.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	today := care.DateOf(now)
	from := firstRelevantDay(today)
	if margin := on.AddDays(-care.OilDays); margin.Before(from) {
		from = margin
	}
	treatments, _, err := loadTreatments(ctx, a.deps.Schedules, a.deps.Applications, names, q.OwnerID, today, from)
	if err != nil {
		return nil, recordError(span, err)
	}
	proposed := care.Treatment{ID: uuid.New(), Application: true, ProductIDs: q.ProductIDs, Method: method, TreeIDs: q.TreeIDs, Dates: []care.Date{on}}
	treatments.all = append(treatments.all, proposed)
	only := append([]uuid.UUID{}, q.ProductIDs...)
	v := ApplicationAdviceView{Clashes: treatments.clashes(&proposed), Years: treatments.years(q.TreeIDs, only)}
	span.SetAttributes(attribute.Int("advice.clashes", len(v.Clashes)))
	span.SetStatus(codes.Ok, "application advice found")
	return v, nil
}

func NewApplicationAdvice(deps *ApplicationAdviceDeps, tracer trace.Tracer) *ApplicationAdvice {
	return &ApplicationAdvice{deps: *deps, tracer: tracer}
}
