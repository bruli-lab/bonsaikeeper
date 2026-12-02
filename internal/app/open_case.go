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

const OpenCaseCmdName = "open_case"

type OpenCaseCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   CaseInput
	At      time.Time
}

func (OpenCaseCmd) Name() string {
	return OpenCaseCmdName
}

type OpenCase struct {
	writer caseWriter
	tracer trace.Tracer
}

func (o *OpenCase) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := o.tracer.Start(ctx, "OpenCase")
	defer span.End()
	co, ok := cmd.(OpenCaseCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(OpenCaseCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()), attribute.Int("case.trees", len(co.Input.TreeIDs)))
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	diagnosis, err := o.writer.diagnosis(ctx, co.OwnerID, &co.Input.Diagnosis)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = o.writer.checkTrees(ctx, co.OwnerID, co.Input.TreeIDs); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := o.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	c, err := health.NewCase(co.ID, co.OwnerID, co.Input.TreeIDs, &details, diagnosis, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = o.writer.cases.Add(ctx, c); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case opened")
	return nil, nil
}

func NewOpenCase(users UserRepository, trees TreeRepository, problems ProblemRepository, cases CaseRepository, tracer trace.Tracer) *OpenCase {
	return &OpenCase{writer: caseWriter{users: users, trees: trees, problems: problems, cases: cases}, tracer: tracer}
}
