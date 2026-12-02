package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindProblemQueryName = "find_problem"

type FindProblemQuery struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Locale string
}

func (FindProblemQuery) Name() string {
	return FindProblemQueryName
}

type FindProblem struct {
	users    UserRepository
	problems ProblemRepository
	tracer   trace.Tracer
}

func (f FindProblem) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindProblem")
	defer span.End()
	q, ok := query.(FindProblemQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindProblemQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("problem.id", q.ID.String()), attribute.String("user.id", q.UserID.String()))
	p, err := findVisibleProblem(ctx, f.problems, q.ID, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	admin, err := isAdmin(ctx, f.users, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "problem found")
	return newProblemView(p, q.UserID, admin, q.Locale), nil
}

func NewFindProblem(users UserRepository, problems ProblemRepository, tracer trace.Tracer) *FindProblem {
	return &FindProblem{users: users, problems: problems, tracer: tracer}
}
