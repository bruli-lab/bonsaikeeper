package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UploadTreePhotoCmdName = "upload_tree_photo"

type UploadTreePhotoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	TreeID  uuid.UUID
	CaseID  uuid.UUID
	Data    []byte
	At      time.Time
}

func (UploadTreePhotoCmd) Name() string {
	return UploadTreePhotoCmdName
}

type UploadTreePhoto struct {
	users  UserRepository
	trees  TreeRepository
	cases  CaseRepository
	store  photoStore
	tracer trace.Tracer
}

func (u *UploadTreePhoto) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UploadTreePhoto")
	defer span.End()
	co, ok := cmd.(UploadTreePhotoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UploadTreePhotoCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("photo.id", co.ID.String()), attribute.String("tree.id", co.TreeID.String()),
		attribute.String("user.id", co.OwnerID.String()), attribute.Int("photo.bytes", len(co.Data)),
	)
	if _, err := findOwnTree(ctx, u.trees, co.TreeID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := u.checkCase(ctx, &co); err != nil {
		return nil, recordError(span, err)
	}
	now, err := userNow(ctx, u.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	img, err := u.store.upload(ctx, co.ID, co.Data)
	if err != nil {
		return nil, recordError(span, err)
	}
	p, err := photo.NewTreePhoto(co.ID, co.OwnerID, co.TreeID, img.File, takenOn(img, photo.DateOf(now)), now)
	if err == nil {
		err = p.LinkCase(co.CaseID)
	}
	if err == nil {
		err = u.store.photos.Add(ctx, p)
	}
	if err != nil {
		u.store.discard(ctx, co.ID)
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree photo uploaded")
	return nil, nil
}

func (u *UploadTreePhoto) checkCase(ctx context.Context, co *UploadTreePhotoCmd) error {
	if co.CaseID == uuid.Nil {
		return nil
	}
	c, err := findOwnCase(ctx, u.cases, co.CaseID, co.OwnerID)
	if err != nil {
		return err
	}
	if !c.Includes(co.TreeID) {
		return health.ErrTreeNotInCase
	}
	return nil
}

func NewUploadTreePhoto(
	users UserRepository, trees TreeRepository, cases CaseRepository, photos PhotoRepository, storage PhotoStorage, images ImageProcessor,
	tracer trace.Tracer,
) *UploadTreePhoto {
	return &UploadTreePhoto{
		users: users, trees: trees, cases: cases, store: photoStore{photos: photos, storage: storage, images: images}, tracer: tracer,
	}
}
