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

const ReopenCaseCmdName = "reopen_case"

type ReopenCaseCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	At      time.Time
}

func (ReopenCaseCmd) Name() string {
	return ReopenCaseCmdName
}

type ReopenCase struct {
	writer caseWriter
	tracer trace.Tracer
}

func (r *ReopenCase) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := r.tracer.Start(ctx, "ReopenCase")
	defer span.End()
	co, ok := cmd.(ReopenCaseCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(ReopenCaseCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	err := r.writer.change(ctx, co.ID, co.OwnerID, co.At, func(c *health.Case, _ health.Date, now time.Time) (*health.Observation, error) {
		return nil, c.Reopen(now)
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case reopened")
	return nil, nil
}

func NewReopenCase(users UserRepository, cases CaseRepository, tracer trace.Tracer) *ReopenCase {
	return &ReopenCase{writer: caseWriter{users: users, cases: cases}, tracer: tracer}
}
