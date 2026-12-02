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

const DiagnoseCaseCmdName = "diagnose_case"

type DiagnoseCaseCmd struct {
	ID            uuid.UUID
	ObservationID uuid.UUID
	OwnerID       uuid.UUID
	Diagnosis     DiagnosisInput
	On            string
	At            time.Time
}

func (DiagnoseCaseCmd) Name() string {
	return DiagnoseCaseCmdName
}

type DiagnoseCase struct {
	writer caseWriter
	tracer trace.Tracer
}

func (d *DiagnoseCase) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DiagnoseCase")
	defer span.End()
	co, ok := cmd.(DiagnoseCaseCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DiagnoseCaseCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	diagnosis, err := d.writer.diagnosis(ctx, co.OwnerID, &co.Diagnosis)
	if err != nil {
		return nil, recordError(span, err)
	}
	err = d.writer.change(ctx, co.ID, co.OwnerID, co.At, func(c *health.Case, today health.Date, now time.Time) (*health.Observation, error) {
		on, err := parseObservedOn(co.On, today)
		if err != nil {
			return nil, err
		}
		changed, err := c.Diagnose(diagnosis, now)
		if err != nil || !changed {
			return nil, err
		}
		return health.NewDiagnosisObservation(co.ObservationID, c, on, today, now)
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case diagnosed")
	return nil, nil
}

func NewDiagnoseCase(users UserRepository, problems ProblemRepository, cases CaseRepository, tracer trace.Tracer) *DiagnoseCase {
	return &DiagnoseCase{writer: caseWriter{users: users, problems: problems, cases: cases}, tracer: tracer}
}
