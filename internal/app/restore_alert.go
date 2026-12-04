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

const RestoreAlertCmdName = "restore_alert"

type RestoreAlertCmd struct {
	OwnerID     uuid.UUID
	Fingerprint string
}

func (RestoreAlertCmd) Name() string {
	return RestoreAlertCmdName
}

type RestoreAlert struct {
	dismissed DismissedAlertRepository
	tracer    trace.Tracer
}

func (r *RestoreAlert) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := r.tracer.Start(ctx, "RestoreAlert")
	defer span.End()
	co, ok := cmd.(RestoreAlertCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RestoreAlertCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()), attribute.String("alert.fingerprint", co.Fingerprint))
	if err := r.dismissed.Delete(ctx, co.OwnerID, co.Fingerprint); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "alert restored")
	return nil, nil
}

func NewRestoreAlert(dismissed DismissedAlertRepository, tracer trace.Tracer) *RestoreAlert {
	return &RestoreAlert{dismissed: dismissed, tracer: tracer}
}
