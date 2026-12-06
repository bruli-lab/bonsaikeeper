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

const DeleteFeedingPlanCmdName = "delete_feeding_plan"

type DeleteFeedingPlanCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteFeedingPlanCmd) Name() string {
	return DeleteFeedingPlanCmdName
}

type DeleteFeedingPlan struct {
	plans  FeedingPlanRepository
	tracer trace.Tracer
}

func (d *DeleteFeedingPlan) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteFeedingPlan")
	defer span.End()
	co, ok := cmd.(DeleteFeedingPlanCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteFeedingPlanCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnPlan(ctx, d.plans, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.plans.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "feeding plan deleted")
	return nil, nil
}

func NewDeleteFeedingPlan(plans FeedingPlanRepository, tracer trace.Tracer) *DeleteFeedingPlan {
	return &DeleteFeedingPlan{plans: plans, tracer: tracer}
}
