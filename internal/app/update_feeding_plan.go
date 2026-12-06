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

const UpdateFeedingPlanCmdName = "update_feeding_plan"

type UpdateFeedingPlanCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   PlanInput
	At      time.Time
}

func (UpdateFeedingPlanCmd) Name() string {
	return UpdateFeedingPlanCmdName
}

type UpdateFeedingPlan struct {
	changer planChanger
	tracer  trace.Tracer
}

func (u *UpdateFeedingPlan) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateFeedingPlan")
	defer span.End()
	co, ok := cmd.(UpdateFeedingPlanCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateFeedingPlanCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	name, prepDay, dosing, err := co.Input.parse()
	if err != nil {
		return nil, recordError(span, err)
	}
	err = u.changer.change(ctx, co.ID, co.OwnerID, co.At, func(p *care.FeedingPlan, now time.Time) error {
		return p.Update(name, prepDay, dosing, now)
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "feeding plan updated")
	return nil, nil
}

func NewUpdateFeedingPlan(users UserRepository, plans FeedingPlanRepository, tracer trace.Tracer) *UpdateFeedingPlan {
	return &UpdateFeedingPlan{changer: planChanger{users: users, plans: plans}, tracer: tracer}
}
