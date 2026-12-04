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

const DismissAlertCmdName = "dismiss_alert"

type DismissAlertCmd struct {
	OwnerID     uuid.UUID
	Fingerprint string
	At          time.Time
}

func (DismissAlertCmd) Name() string {
	return DismissAlertCmdName
}

type DismissAlert struct {
	reader alertReader
	tracer trace.Tracer
}

func (d *DismissAlert) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DismissAlert")
	defer span.End()
	co, ok := cmd.(DismissAlertCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DismissAlertCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()), attribute.String("alert.fingerprint", co.Fingerprint))
	found, err := d.reader.find(ctx, co.OwnerID, co.At, "")
	if err != nil {
		return nil, recordError(span, err)
	}
	if !found.has(co.Fingerprint) {
		return nil, recordError(span, ErrAlertNotFound)
	}
	if err = d.reader.dismissed.Add(ctx, co.OwnerID, co.Fingerprint, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = d.reader.dismissed.Prune(ctx, co.OwnerID, found.fingerprints()); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "alert dismissed")
	return nil, nil
}

func NewDismissAlert(users UserRepository, facts AlertFactsReader, dismissed DismissedAlertRepository, tracer trace.Tracer) *DismissAlert {
	return &DismissAlert{reader: alertReader{users: users, facts: facts, dismissed: dismissed}, tracer: tracer}
}
