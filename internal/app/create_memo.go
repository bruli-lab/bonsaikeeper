package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateMemoCmdName = "create_memo"

type CreateMemoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	CaseID  uuid.UUID
	Input   MemoInput
	At      time.Time
}

func (CreateMemoCmd) Name() string {
	return CreateMemoCmdName
}

type CreateMemo struct {
	writer memoWriter
	tracer trace.Tracer
}

func (c *CreateMemo) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateMemo")
	defer span.End()
	co, ok := cmd.(CreateMemoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateMemoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.ID.String()), attribute.Int("memo.trees", len(co.Input.TreeIDs)), attribute.String("user.id", co.OwnerID.String()))
	plan, err := co.Input.parse()
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.writer.checkTrees(ctx, co.Input.TreeIDs, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err = c.writer.checkCase(ctx, co.CaseID, co.OwnerID, co.Input.TreeIDs, co.Input.TreeIDs); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, c.writer.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	m, err := memo.New(co.ID, co.OwnerID, &plan.details, co.Input.TreeIDs, plan.repeat, plan.on, care.DateOf(now), now)
	if err != nil {
		return nil, recordError(span, err)
	}
	m.LinkCase(co.CaseID)
	if err = c.writer.memos.Add(ctx, m); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo created")
	return nil, nil
}

func NewCreateMemo(users UserRepository, trees TreeRepository, cases CaseRepository, memos MemoRepository, tracer trace.Tracer) *CreateMemo {
	return &CreateMemo{writer: memoWriter{users: users, trees: trees, cases: cases, memos: memos}, tracer: tracer}
}
