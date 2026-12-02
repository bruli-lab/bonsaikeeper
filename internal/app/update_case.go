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

const UpdateCaseCmdName = "update_case"

type UpdateCaseCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   CaseInput
	At      time.Time
}

func (UpdateCaseCmd) Name() string {
	return UpdateCaseCmdName
}

type UpdateCase struct {
	writer caseWriter
	tracer trace.Tracer
}

func (u *UpdateCase) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateCase")
	defer span.End()
	co, ok := cmd.(UpdateCaseCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateCaseCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.checkTrees(ctx, co.OwnerID, co.Input.TreeIDs); err != nil {
		return nil, recordError(span, err)
	}
	err = u.writer.change(ctx, co.ID, co.OwnerID, co.At, func(c *health.Case, today health.Date, now time.Time) (*health.Observation, error) {
		return nil, c.Update(co.Input.TreeIDs, &details, today, now)
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case updated")
	return nil, nil
}

func NewUpdateCase(users UserRepository, trees TreeRepository, problems ProblemRepository, cases CaseRepository, tracer trace.Tracer) *UpdateCase {
	return &UpdateCase{writer: caseWriter{users: users, trees: trees, problems: problems, cases: cases}, tracer: tracer}
}
