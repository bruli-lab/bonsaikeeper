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

const CreateFeedingPlanCmdName = "create_feeding_plan"

type CreateFeedingPlanCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   PlanInput
	At      time.Time
}

func (CreateFeedingPlanCmd) Name() string {
	return CreateFeedingPlanCmdName
}

type CreateFeedingPlan struct {
	users  UserRepository
	plans  FeedingPlanRepository
	tracer trace.Tracer
}

func (c *CreateFeedingPlan) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateFeedingPlan")
	defer span.End()
	co, ok := cmd.(CreateFeedingPlanCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateFeedingPlanCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	name, prepDay, dosing, err := co.Input.parse()
	if err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, c.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	p, err := care.NewFeedingPlan(co.ID, co.OwnerID, name, prepDay, dosing, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.plans.Add(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "feeding plan created")
	return nil, nil
}

func NewCreateFeedingPlan(users UserRepository, plans FeedingPlanRepository, tracer trace.Tracer) *CreateFeedingPlan {
	return &CreateFeedingPlan{users: users, plans: plans, tracer: tracer}
}
