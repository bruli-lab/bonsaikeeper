package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const RequestRecoveryCmdName = "request_recovery"

type RequestRecoveryCmd struct {
	OwnerID uuid.UUID
	Copy    string
	At      time.Time
}

func (RequestRecoveryCmd) Name() string {
	return RequestRecoveryCmdName
}

type RequestRecovery struct {
	users      UserRepository
	recoveries RecoveryRepository
	tracer     trace.Tracer
}

func (h *RequestRecovery) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "RequestRecovery")
	defer span.End()
	co, ok := cmd.(RequestRecoveryCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RequestRecoveryCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()), attribute.String("recovery.copy", co.Copy))
	if err := h.request(ctx, &co); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "recovery requested")
	return nil, nil
}

func (h *RequestRecovery) request(ctx context.Context, co *RequestRecoveryCmd) error {
	found, err := h.recoveries.FindByOwner(ctx, co.OwnerID)
	if err != nil && !errors.Is(err, backup.ErrRecoveryNotFound) {
		return err
	}
	if err == nil && (found.Loaded() || !found.Data().StartedAt.IsZero()) {
		found.Retry(co.At)
		return h.recoveries.Save(ctx, found)
	}
	if err := checkRecoverable(ctx, h.users, h.recoveries, co.OwnerID); err != nil {
		return err
	}
	requested, err := backup.NewRecovery(co.OwnerID, co.Copy, co.At)
	if err != nil {
		return err
	}
	return h.recoveries.Save(ctx, requested)
}

func isNotRecoverable(err error) bool {
	return errors.Is(err, backup.ErrNotEmpty) || errors.Is(err, user.ErrForbidden)
}

func NewRequestRecovery(users UserRepository, recoveries RecoveryRepository, tracer trace.Tracer) *RequestRecovery {
	return &RequestRecovery{users: users, recoveries: recoveries, tracer: tracer}
}
