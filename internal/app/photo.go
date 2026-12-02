package app

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
)

type PhotoView struct {
	ID           uuid.UUID
	TreeID       uuid.UUID
	CaseID       uuid.UUID
	TakenOn      string
	Caption      string
	Width        int
	Height       int
	MediumWidth  int
	MediumHeight int
	ThumbWidth   int
	ThumbHeight  int
	Cover        bool
}

type PhotoFile struct {
	Body        io.ReadCloser
	ContentType string
}

func newPhotoView(p *photo.Photo, cover bool) PhotoView {
	f := p.File()
	view := PhotoView{
		ID:      p.ID(),
		TreeID:  p.TreeID(),
		CaseID:  p.CaseID(),
		TakenOn: p.TakenOn().String(),
		Caption: p.Caption().String(),
		Width:   f.Width,
		Height:  f.Height,
		Cover:   cover,
	}
	view.MediumWidth, view.MediumHeight = f.Fit(photo.MediumEdge)
	view.ThumbWidth, view.ThumbHeight = f.Fit(photo.ThumbEdge)
	return view
}

type photoStore struct {
	photos  PhotoRepository
	storage PhotoStorage
	images  ImageProcessor
}

func (s photoStore) upload(ctx context.Context, id uuid.UUID, data []byte) (*ProcessedImage, error) {
	if len(data) > photo.MaxBytes {
		return nil, photo.ErrTooLarge
	}
	img, err := s.images.Process(ctx, data)
	if err != nil {
		return nil, err
	}
	files := []struct {
		size        photo.Size
		contentType string
		data        []byte
	}{
		{size: photo.Original, contentType: img.File.Format.ContentType(), data: data},
		{size: photo.Medium, contentType: photo.JPEG.ContentType(), data: img.Medium},
		{size: photo.Thumb, contentType: photo.JPEG.ContentType(), data: img.Thumb},
	}
	for _, f := range files {
		if err = s.storage.Put(ctx, id, f.size, f.contentType, f.data); err != nil {
			s.discard(ctx, id)
			return nil, err
		}
	}
	return img, nil
}

func (s photoStore) discard(ctx context.Context, ids ...uuid.UUID) {
	for _, id := range ids {
		if err := s.storage.Delete(ctx, id); err != nil {
			trace.SpanFromContext(ctx).RecordError(err)
		}
	}
}

func takenOn(img *ProcessedImage, today photo.Date) photo.Date {
	if img.TakenAt.IsZero() {
		return today
	}
	if d := photo.DateOf(img.TakenAt); !d.After(today) {
		return d
	}
	return today
}

func userNow(ctx context.Context, users UserRepository, userID uuid.UUID, at time.Time) (time.Time, error) {
	u, err := users.FindByID(ctx, userID)
	if err != nil {
		return time.Time{}, err
	}
	return at.In(u.Timezone().Location()), nil
}

func findOwnTreePhoto(ctx context.Context, photos PhotoRepository, id, ownerID uuid.UUID) (*photo.Photo, error) {
	p, err := photos.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.IsLabel() || !p.OwnedBy(ownerID) {
		return nil, photo.ErrNotFound
	}
	return p, nil
}

func findLabelID(ctx context.Context, photos PhotoRepository, productID uuid.UUID) (uuid.UUID, error) {
	label, err := photos.FindLabel(ctx, productID)
	switch {
	case errors.Is(err, photo.ErrNotFound):
		return uuid.Nil, nil
	case err != nil:
		return uuid.Nil, err
	}
	return label.ID(), nil
}
