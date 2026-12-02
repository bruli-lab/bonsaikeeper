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

const CloseCaseCmdName = "close_case"

type CloseCaseCmd struct {
	ID       uuid.UUID
	OwnerID  uuid.UUID
	ClosedOn string
	Results  map[uuid.UUID]string
	Lessons  string
	At       time.Time
}

func (CloseCaseCmd) Name() string {
	return CloseCaseCmdName
}

type CloseCase struct {
	writer caseWriter
	tracer trace.Tracer
}

func (cl *CloseCase) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := cl.tracer.Start(ctx, "CloseCase")
	defer span.End()
	co, ok := cmd.(CloseCaseCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CloseCaseCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	lessons, err := health.ParseText(co.Lessons, health.MaxLessonsLength, health.ErrInvalidLessons)
	if err != nil {
		return nil, recordError(span, err)
	}
	results := make(map[uuid.UUID]health.Result, len(co.Results))
	for id, value := range co.Results {
		if results[id], err = health.ParseResult(value); err != nil {
			return nil, recordError(span, err)
		}
	}
	err = cl.writer.change(ctx, co.ID, co.OwnerID, co.At, func(c *health.Case, today health.Date, now time.Time) (*health.Observation, error) {
		closedOn, err := health.ParseDate(co.ClosedOn)
		if err != nil {
			return nil, health.ErrInvalidClosedOn
		}
		return nil, c.Close(closedOn, results, lessons, today, now)
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case closed")
	return nil, nil
}

func NewCloseCase(users UserRepository, cases CaseRepository, tracer trace.Tracer) *CloseCase {
	return &CloseCase{writer: caseWriter{users: users, cases: cases}, tracer: tracer}
}
