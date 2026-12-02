package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const ListProblemsQueryName = "list_problems"

type ListProblemsQuery struct {
	UserID uuid.UUID
	Locale string
}

func (ListProblemsQuery) Name() string {
	return ListProblemsQueryName
}

type ListProblems struct {
	users    UserRepository
	problems ProblemRepository
	tracer   trace.Tracer
}

func (l ListProblems) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListProblems")
	defer span.End()
	q, ok := query.(ListProblemsQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListProblemsQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.UserID.String()))
	admin, err := isAdmin(ctx, l.users, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	visible, err := l.problems.FindVisible(ctx, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]ProblemView, 0, len(visible))
	for _, p := range visible {
		if p.VisibleTo(q.UserID) {
			views = append(views, newProblemView(p, q.UserID, admin, q.Locale))
		}
	}
	collator := collate.New(language.Make(q.Locale), collate.IgnoreCase)
	slices.SortStableFunc(views, func(a, b ProblemView) int { return collator.CompareString(a.Name, b.Name) })
	span.SetStatus(codes.Ok, "problems listed")
	return views, nil
}

func NewListProblems(users UserRepository, problems ProblemRepository, tracer trace.Tracer) *ListProblems {
	return &ListProblems{users: users, problems: problems, tracer: tracer}
}
