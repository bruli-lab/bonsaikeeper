package app

import (
	"context"
	"errors"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	TestBackupCmdName = "test_backup"
	backupTestFile    = "connection-test.txt"
)

type TestBackupCmd struct {
	OwnerID uuid.UUID
	Input   BackupInput
}

func (TestBackupCmd) Name() string {
	return TestBackupCmdName
}

type TestBackup struct {
	writer backupWriter
	stores BackupStores
	tracer trace.Tracer
}

func (h *TestBackup) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "TestBackup")
	defer span.End()
	co, ok := cmd.(TestBackupCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(TestBackupCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()))
	destination, err := h.writer.destination(&co.Input)
	if err != nil {
		return nil, recordError(span, err)
	}
	secret, err := h.secret(ctx, &co)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = tryStore(ctx, h.stores.Open(&destination, secret), destination.Folder); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "backup storage tested")
	return nil, nil
}

func (h *TestBackup) secret(ctx context.Context, co *TestBackupCmd) (backup.Secret, error) {
	if !co.Input.Secret.IsZero() {
		return co.Input.Secret, nil
	}
	found, err := h.writer.backups.FindByOwner(ctx, co.OwnerID)
	if errors.Is(err, backup.ErrNotFound) {
		return backup.Secret{}, backup.ErrInvalidSecret
	}
	if err != nil {
		return backup.Secret{}, err
	}
	return h.writer.box.Open(co.OwnerID, found.Settings().SealedSecret)
}

func tryStore(ctx context.Context, store BackupStore, folder string) error {
	key := folder + "/" + backupTestFile
	if err := store.Put(ctx, key, "text/plain", []byte("bonsaiKeeper\n")); err != nil {
		return err
	}
	if _, err := store.List(ctx, key); err != nil {
		return err
	}
	return store.Delete(ctx, key)
}

func NewTestBackup(backups BackupRepository, box SecretBox, stores BackupStores, own BackupPlace, tracer trace.Tracer) *TestBackup {
	return &TestBackup{writer: backupWriter{backups: backups, box: box, own: own}, stores: stores, tracer: tracer}
}
