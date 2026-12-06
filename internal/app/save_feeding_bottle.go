package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SaveFeedingBottleCmdName = "save_feeding_bottle"

type SaveFeedingBottleCmd struct {
	PlanID   uuid.UUID
	BottleID uuid.UUID
	OwnerID  uuid.UUID
	Input    BottleInput
	At       time.Time
}

func (SaveFeedingBottleCmd) Name() string {
	return SaveFeedingBottleCmdName
}

type SaveFeedingBottle struct {
	changer  planChanger
	products ProductRepository
	tracer   trace.Tracer
}

func (s *SaveFeedingBottle) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := s.tracer.Start(ctx, "SaveFeedingBottle")
	defer span.End()
	co, ok := cmd.(SaveFeedingBottleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SaveFeedingBottleCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("plan.id", co.PlanID.String()), attribute.String("bottle.id", co.BottleID.String()), attribute.String("user.id", co.OwnerID.String()),
	)
	bottle, err := co.Input.bottle(co.BottleID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkVisibleProducts(ctx, s.products, co.OwnerID, bottle.Products); err != nil {
		return nil, recordError(span, err)
	}
	err = s.changer.change(ctx, co.PlanID, co.OwnerID, co.At, func(p *care.FeedingPlan, now time.Time) error {
		return p.SaveBottle(&bottle, now)
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "bottle saved")
	return nil, nil
}

func NewSaveFeedingBottle(users UserRepository, products ProductRepository, plans FeedingPlanRepository, tracer trace.Tracer) *SaveFeedingBottle {
	return &SaveFeedingBottle{changer: planChanger{users: users, plans: plans}, products: products, tracer: tracer}
}
