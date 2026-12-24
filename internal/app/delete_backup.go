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

const DeleteBackupCmdName = "delete_backup"

type DeleteBackupCmd struct {
	OwnerID uuid.UUID
}

func (DeleteBackupCmd) Name() string {
	return DeleteBackupCmdName
}

type DeleteBackup struct {
	backups BackupRepository
	tracer  trace.Tracer
}

func (h *DeleteBackup) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "DeleteBackup")
	defer span.End()
	co, ok := cmd.(DeleteBackupCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteBackupCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()))
	if err := h.backups.Delete(ctx, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "backup settings deleted")
	return nil, nil
}

func NewDeleteBackup(backups BackupRepository, tracer trace.Tracer) *DeleteBackup {
	return &DeleteBackup{backups: backups, tracer: tracer}
}
