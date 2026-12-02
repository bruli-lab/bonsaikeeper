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

const AddObservationCmdName = "add_observation"

type AddObservationCmd struct {
	ID      uuid.UUID
	CaseID  uuid.UUID
	OwnerID uuid.UUID
	On      string
	Trend   string
	Notes   string
	At      time.Time
}

func (AddObservationCmd) Name() string {
	return AddObservationCmdName
}

type AddObservation struct {
	writer caseWriter
	tracer trace.Tracer
}

func (a *AddObservation) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := a.tracer.Start(ctx, "AddObservation")
	defer span.End()
	co, ok := cmd.(AddObservationCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(AddObservationCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("observation.id", co.ID.String()), attribute.String("case.id", co.CaseID.String()), attribute.String("user.id", co.OwnerID.String()),
	)
	trend, err := health.ParseTrend(co.Trend)
	if err != nil {
		return nil, recordError(span, err)
	}
	notes, err := health.ParseText(co.Notes, health.MaxNotesLength, health.ErrInvalidNotes)
	if err != nil {
		return nil, recordError(span, err)
	}
	c, err := findOwnCase(ctx, a.writer.cases, co.CaseID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := a.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	on, err := parseObservedOn(co.On, today)
	if err != nil {
		return nil, recordError(span, err)
	}
	o, err := health.NewObservation(co.ID, c, on, trend, notes, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = a.writer.cases.AddObservation(ctx, o); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "follow-up added")
	return nil, nil
}

func NewAddObservation(users UserRepository, cases CaseRepository, tracer trace.Tracer) *AddObservation {
	return &AddObservation{writer: caseWriter{users: users, cases: cases}, tracer: tracer}
}
