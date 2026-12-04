package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const PlanWorkCmdName = "plan_work"

type PlanWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	CaseID  uuid.UUID
	Input   WorkInput
	At      time.Time
}

func (PlanWorkCmd) Name() string {
	return PlanWorkCmdName
}

type PlanWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (p *PlanWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PlanWork")
	defer span.End()
	co, ok := cmd.(PlanWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PlanWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("planned_work.id", co.ID.String()), attribute.Int("planned_work.trees", len(co.Input.TreeIDs)), attribute.String("user.id", co.OwnerID.String()),
	)
	details, err := co.Input.parse(work.ErrInvalidDueOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.writer.ownTrees(ctx, co.Input.TreeIDs, co.OwnerID, true); err != nil {
		return nil, recordError(span, err)
	}
	if err = p.writer.checkCase(ctx, co.CaseID, co.OwnerID, co.Input.TreeIDs); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := p.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	planned, err := work.NewPlanned(co.ID, co.OwnerID, co.Input.TreeIDs, &details, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	planned.LinkCase(co.CaseID)
	planned.SetYearly(co.Input.Yearly)
	if err = p.writer.planned.Add(ctx, planned); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work planned")
	return nil, nil
}

func NewPlanWork(users UserRepository, trees TreeRepository, cases CaseRepository, planned PlannedWorkRepository, tracer trace.Tracer) *PlanWork {
	return &PlanWork{writer: workWriter{users: users, trees: trees, cases: cases, planned: planned}, tracer: tracer}
}
