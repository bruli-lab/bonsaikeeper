package app

import (
	"context"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DeleteObservationCmdName = "delete_observation"

type DeleteObservationCmd struct {
	ID      uuid.UUID
	CaseID  uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteObservationCmd) Name() string {
	return DeleteObservationCmdName
}

type DeleteObservation struct {
	cases  CaseRepository
	tracer trace.Tracer
}

func (d DeleteObservation) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteObservation")
	defer span.End()
	co, ok := cmd.(DeleteObservationCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteObservationCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("observation.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	c, err := findOwnCase(ctx, d.cases, co.CaseID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !c.IsOpen() {
		return nil, recordError(span, health.ErrCaseClosed)
	}
	o, err := d.cases.FindObservation(ctx, co.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if o.CaseID() != c.ID() || o.IsDiagnosis() {
		return nil, recordError(span, health.ErrObservationNotFound)
	}
	if err = d.cases.DeleteObservation(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "follow-up deleted")
	return nil, nil
}

func NewDeleteObservation(cases CaseRepository, tracer trace.Tracer) *DeleteObservation {
	return &DeleteObservation{cases: cases, tracer: tracer}
}
