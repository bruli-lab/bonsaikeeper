package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DeleteProblemCmdName = "delete_problem"

type DeleteProblemCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
}

func (DeleteProblemCmd) Name() string {
	return DeleteProblemCmdName
}

type DeleteProblem struct {
	users    UserRepository
	problems ProblemRepository
	tracer   trace.Tracer
}

func (d DeleteProblem) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteProblem")
	defer span.End()
	co, ok := cmd.(DeleteProblemCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteProblemCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("problem.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	if _, err := findEditableProblem(ctx, d.users, d.problems, co.ID, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.problems.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "problem deleted")
	return nil, nil
}

func NewDeleteProblem(users UserRepository, problems ProblemRepository, tracer trace.Tracer) *DeleteProblem {
	return &DeleteProblem{users: users, problems: problems, tracer: tracer}
}
