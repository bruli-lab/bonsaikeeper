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

const RequestBackupCmdName = "request_backup"

type RequestBackupCmd struct {
	OwnerID uuid.UUID
	At      time.Time
}

func (RequestBackupCmd) Name() string {
	return RequestBackupCmdName
}

type RequestBackup struct {
	backups BackupRepository
	tracer  trace.Tracer
}

func (h *RequestBackup) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "RequestBackup")
	defer span.End()
	co, ok := cmd.(RequestBackupCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RequestBackupCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()))
	if err := h.backups.Request(ctx, co.OwnerID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "backup requested")
	return nil, nil
}

func NewRequestBackup(backups BackupRepository, tracer trace.Tracer) *RequestBackup {
	return &RequestBackup{backups: backups, tracer: tracer}
}
