package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateProblemCmdName = "update_problem"

type UpdateProblemCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
	Input   ProblemInput
	At      time.Time
}

func (UpdateProblemCmd) Name() string {
	return UpdateProblemCmdName
}

type UpdateProblem struct {
	users    UserRepository
	problems ProblemRepository
	tracer   trace.Tracer
}

func (u UpdateProblem) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateProblem")
	defer span.End()
	co, ok := cmd.(UpdateProblemCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateProblemCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("problem.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	p, err := findEditableProblem(ctx, u.users, u.problems, co.ID, co.ActorID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.Update(&details, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.problems.Update(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "problem updated")
	return nil, nil
}

func NewUpdateProblem(users UserRepository, problems ProblemRepository, tracer trace.Tracer) *UpdateProblem {
	return &UpdateProblem{users: users, problems: problems, tracer: tracer}
}
