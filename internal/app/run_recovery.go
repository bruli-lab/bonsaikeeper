package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const RunRecoveryCmdName = "run_recovery"

type RunRecoveryCmd struct {
	OwnerID uuid.UUID
	At      time.Time
}

func (RunRecoveryCmd) Name() string {
	return RunRecoveryCmdName
}

type RunRecoveryDeps struct {
	RecoveryDeps
	Photos  PhotoRepository
	Storage PhotoStorage
	Images  ImageProcessor
}

type RunRecovery struct {
	deps   RunRecoveryDeps
	reader copyReader
	photos photoStore
	tracer trace.Tracer
}

func (h *RunRecovery) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "RunRecovery")
	defer span.End()
	co, ok := cmd.(RunRecoveryCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RunRecoveryCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()))
	r, err := h.deps.Recoveries.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !r.Due(co.At) {
		span.SetStatus(codes.Ok, "recovery not due")
		return nil, nil
	}
	r.Start(co.At)
	if err = h.deps.Recoveries.Save(ctx, r); err != nil {
		return nil, recordError(span, err)
	}
	begun := time.Now()
	now := func() time.Time { return co.At.Add(time.Since(begun)) }
	err = h.recover(ctx, r, now)
	switch {
	case err == nil:
		r.Finish(now())
	case ctx.Err() != nil:
		r.Interrupt(now())
	default:
		r.Fail(backup.ReasonOf(err), now())
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backupSaveTimeout)
	defer cancel()
	if err = errors.Join(err, h.deps.Recoveries.Save(saveCtx, r)); err != nil {
		return nil, recordError(span, err)
	}
	done := r.Data().Recovered
	span.SetAttributes(attribute.Int("recovery.photos", done.Photos), attribute.Int("recovery.missing", done.Missing))
	span.SetStatus(codes.Ok, "copy recovered")
	return nil, nil
}

func (h *RunRecovery) recover(ctx context.Context, r *backup.Recovery, now func() time.Time) error {
	store, folder, err := h.reader.open(ctx, r.OwnerID())
	if err != nil {
		return err
	}
	if !r.Loaded() {
		if err := h.load(ctx, store, folder, r, now()); err != nil {
			return err
		}
	}
	photos, err := h.deps.Photos.FindByOwner(ctx, r.OwnerID())
	if err != nil {
		return err
	}
	recovered, missing := 0, 0
	for _, p := range photos {
		found, err := h.recoverPhoto(ctx, store, folder, p)
		if err != nil {
			return err
		}
		if found {
			recovered++
		} else {
			missing++
		}
		r.Progress(recovered, missing)
		if err := h.deps.Recoveries.Save(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (h *RunRecovery) load(ctx context.Context, store BackupStore, folder string, r *backup.Recovery, now time.Time) error {
	if err := requireAdmin(ctx, h.deps.Users, r.OwnerID()); err != nil {
		return err
	}
	doc, err := h.reader.read(ctx, store, folder, r.Copy(), r.OwnerID())
	if err != nil {
		return err
	}
	data := r.Data()
	loaded := backup.RestoreRecovery(&data)
	loaded.Load(len(doc.Tables["photos"]), now)
	if err := h.deps.Recoveries.Load(ctx, loaded, doc.Tables); err != nil {
		return err
	}
	*r = *loaded
	return nil
}

func (h *RunRecovery) recoverPhoto(ctx context.Context, store BackupStore, folder string, p *photo.Photo) (bool, error) {
	stored, err := h.deps.Storage.Get(ctx, p.ID(), photo.Thumb)
	if err == nil {
		return true, stored.Close()
	}
	if !errors.Is(err, photo.ErrNotFound) {
		return false, err
	}
	data, err := store.Get(ctx, photoKey(folder, p), photo.MaxBytes)
	if errors.Is(err, backup.ErrFileNotFound) || errors.Is(err, backup.ErrInvalidCopy) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = h.photos.upload(ctx, p.ID(), data)
	if isBrokenImage(err) {
		trace.SpanFromContext(ctx).RecordError(err)
		return false, nil
	}
	return err == nil, err
}

func isBrokenImage(err error) bool {
	for _, broken := range []error{
		photo.ErrInvalidImage, photo.ErrUnsupportedFormat, photo.ErrTooLarge, photo.ErrTooManyPixels, photo.ErrTooDemanding,
	} {
		if errors.Is(err, broken) {
			return true
		}
	}
	return false
}

func photoKey(folder string, p *photo.Photo) string {
	return folder + "/photos/" + p.ID().String() + "." + p.File().Format.Extension()
}

func NewRunRecovery(deps *RunRecoveryDeps, tracer trace.Tracer) *RunRecovery {
	return &RunRecovery{
		deps: *deps, reader: deps.reader(), photos: photoStore{photos: deps.Photos, storage: deps.Storage, images: deps.Images}, tracer: tracer,
	}
}
