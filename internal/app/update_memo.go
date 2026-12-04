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

const UpdateMemoCmdName = "update_memo"

type UpdateMemoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   MemoInput
	At      time.Time
}

func (UpdateMemoCmd) Name() string {
	return UpdateMemoCmdName
}

type UpdateMemo struct {
	writer memoWriter
	tracer trace.Tracer
}

func (u *UpdateMemo) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateMemo")
	defer span.End()
	co, ok := cmd.(UpdateMemoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateMemoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	m, err := findOwnMemo(ctx, u.writer.memos, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	plan, err := co.Input.parse()
	if err != nil {
		return nil, recordError(span, err)
	}
	added := make([]uuid.UUID, 0, len(co.Input.TreeIDs))
	for _, treeID := range co.Input.TreeIDs {
		if !m.Includes(treeID) {
			added = append(added, treeID)
		}
	}
	if err = u.writer.checkTrees(ctx, added, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.checkCase(ctx, m.CaseID(), co.OwnerID, co.Input.TreeIDs, added); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, u.writer.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = m.Update(&plan.details, co.Input.TreeIDs, plan.repeat, plan.on, care.DateOf(now), now); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.writer.memos.Update(ctx, m); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo updated")
	return nil, nil
}

func NewUpdateMemo(users UserRepository, trees TreeRepository, cases CaseRepository, memos MemoRepository, tracer trace.Tracer) *UpdateMemo {
	return &UpdateMemo{writer: memoWriter{users: users, trees: trees, cases: cases, memos: memos}, tracer: tracer}
}
