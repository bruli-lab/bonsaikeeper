package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DescribePhotoCmdName = "describe_photo"

type DescribePhotoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	TakenOn string
	Caption string
	At      time.Time
}

func (DescribePhotoCmd) Name() string {
	return DescribePhotoCmdName
}

type DescribePhoto struct {
	users  UserRepository
	photos PhotoRepository
	tracer trace.Tracer
}

func (d DescribePhoto) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DescribePhoto")
	defer span.End()
	co, ok := cmd.(DescribePhotoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DescribePhotoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("photo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	date, err := photo.ParseDate(co.TakenOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	caption, err := photo.ParseCaption(co.Caption)
	if err != nil {
		return nil, recordError(span, err)
	}
	p, err := findOwnTreePhoto(ctx, d.photos, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	now, err := userNow(ctx, d.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.Describe(date, caption, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = d.photos.Update(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "photo described")
	return nil, nil
}

func NewDescribePhoto(users UserRepository, photos PhotoRepository, tracer trace.Tracer) *DescribePhoto {
	return &DescribePhoto{users: users, photos: photos, tracer: tracer}
}
