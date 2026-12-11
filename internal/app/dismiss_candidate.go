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

const DismissCandidateCmdName = "dismiss_candidate"

type DismissCandidateCmd struct {
	CaseID    uuid.UUID
	OwnerID   uuid.UUID
	ProblemID uuid.UUID
}

func (DismissCandidateCmd) Name() string {
	return DismissCandidateCmdName
}

type DismissCandidate struct {
	cases       CaseRepository
	suggestions DiagnosisSuggestionRepository
	tracer      trace.Tracer
}

func NewDismissCandidate(cases CaseRepository, suggestions DiagnosisSuggestionRepository, tracer trace.Tracer) *DismissCandidate {
	return &DismissCandidate{cases: cases, suggestions: suggestions, tracer: tracer}
}

func (d *DismissCandidate) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DismissCandidate")
	defer span.End()
	co, ok := cmd.(DismissCandidateCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DismissCandidateCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("case.id", co.CaseID.String()), attribute.String("user.id", co.OwnerID.String()),
		attribute.String("problem.id", co.ProblemID.String()),
	)
	c, err := findOwnCase(ctx, d.cases, co.CaseID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !c.IsOpen() {
		return nil, recordError(span, health.ErrCaseClosed)
	}
	suggestion, err := d.suggestions.FindByCase(ctx, c.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = suggestion.Dismiss(co.ProblemID); err != nil {
		return nil, recordError(span, err)
	}
	if err = d.suggestions.SaveDismissed(ctx, suggestion); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "candidate dismissed")
	return nil, nil
}
