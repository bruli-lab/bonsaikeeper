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

const UpdatePlannedWorkCmdName = "update_planned_work"

type UpdatePlannedWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   WorkInput
	At      time.Time
}

func (UpdatePlannedWorkCmd) Name() string {
	return UpdatePlannedWorkCmdName
}

type UpdatePlannedWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (u *UpdatePlannedWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdatePlannedWork")
	defer span.End()
	co, ok := cmd.(UpdatePlannedWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdatePlannedWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	p, err := findOwnPlanned(ctx, u.writer.planned, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.parse(work.ErrInvalidDueOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	added := make([]uuid.UUID, 0, len(co.Input.TreeIDs))
	for _, treeID := range co.Input.TreeIDs {
		if !p.Includes(treeID) {
			added = append(added, treeID)
		}
	}
	if len(added) > 0 {
		if err = u.writer.ownTrees(ctx, added, co.OwnerID, true); err != nil {
			return nil, recordError(span, err)
		}
	}
	if err = u.writer.checkCase(ctx, p.CaseID(), co.OwnerID, added); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := u.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.Update(&details, co.Input.TreeIDs, today, now); err != nil {
		return nil, recordError(span, err)
	}
	p.SetYearly(co.Input.Yearly)
	if err = u.writer.planned.Update(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work updated")
	return nil, nil
}

func NewUpdatePlannedWork(
	users UserRepository, trees TreeRepository, cases CaseRepository, planned PlannedWorkRepository, tracer trace.Tracer,
) *UpdatePlannedWork {
	return &UpdatePlannedWork{writer: workWriter{users: users, trees: trees, cases: cases, planned: planned}, tracer: tracer}
}
