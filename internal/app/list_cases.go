package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListCasesQueryName = "list_cases"

type ListCasesQuery struct {
	OwnerID uuid.UUID
	Locale  string
	TreeID  uuid.UUID
	At      time.Time
}

func (ListCasesQuery) Name() string {
	return ListCasesQueryName
}

type ListCases struct {
	reader caseReader
	tracer trace.Tracer
}

func (l *ListCases) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListCases")
	defer span.End()
	q, ok := query.(ListCasesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListCasesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("tree.id", q.TreeID.String()))
	cases, err := l.reader.cases.FindByOwner(ctx, q.OwnerID, q.TreeID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := l.reader.names(ctx, q.OwnerID, q.Locale, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]CaseView, 0, len(cases))
	for _, c := range cases {
		if c.OwnedBy(q.OwnerID) {
			views = append(views, names.view(c))
		}
	}
	span.SetAttributes(attribute.Int("cases.count", len(views)))
	span.SetStatus(codes.Ok, "cases listed")
	return views, nil
}

func NewListCases(
	users UserRepository, species SpeciesRepository, trees TreeRepository, problems ProblemRepository, cases CaseRepository, tracer trace.Tracer,
) *ListCases {
	return &ListCases{reader: caseReader{users: users, species: species, trees: trees, problems: problems, cases: cases}, tracer: tracer}
}
