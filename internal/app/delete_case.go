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

const DeleteCaseCmdName = "delete_case"

type DeleteCaseCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteCaseCmd) Name() string {
	return DeleteCaseCmdName
}

type DeleteCase struct {
	cases  CaseRepository
	tracer trace.Tracer
}

func (d DeleteCase) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteCase")
	defer span.End()
	co, ok := cmd.(DeleteCaseCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteCaseCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnCase(ctx, d.cases, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.cases.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case deleted")
	return nil, nil
}

func NewDeleteCase(cases CaseRepository, tracer trace.Tracer) *DeleteCase {
	return &DeleteCase{cases: cases, tracer: tracer}
}
