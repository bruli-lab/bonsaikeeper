package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateProblemCmdName = "create_problem"

type CreateProblemCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
	Catalog bool
	Input   ProblemInput
	At      time.Time
}

func (CreateProblemCmd) Name() string {
	return CreateProblemCmdName
}

type CreateProblem struct {
	users    UserRepository
	problems ProblemRepository
	tracer   trace.Tracer
}

func (c CreateProblem) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateProblem")
	defer span.End()
	co, ok := cmd.(CreateProblemCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateProblemCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("problem.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()), attribute.Bool("problem.catalog", co.Catalog),
	)
	if co.Catalog {
		if err := requireAdmin(ctx, c.users, co.ActorID); err != nil {
			return nil, recordError(span, err)
		}
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	var p *health.Problem
	if co.Catalog {
		p, err = health.NewCatalogProblem(co.ID, &details, co.At)
	} else {
		p, err = health.NewPrivateProblem(co.ID, co.ActorID, &details, co.At)
	}
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.problems.Add(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "problem created")
	return nil, nil
}

func NewCreateProblem(users UserRepository, problems ProblemRepository, tracer trace.Tracer) *CreateProblem {
	return &CreateProblem{users: users, problems: problems, tracer: tracer}
}
