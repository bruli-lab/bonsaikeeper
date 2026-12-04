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

const DoMemoCmdName = "do_memo"

type DoMemoCmd struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	DoneID        uuid.UUID
	ExpectedDueOn string
	DoneOn        string
	At            time.Time
}

func (DoMemoCmd) Name() string {
	return DoMemoCmdName
}

type DoMemo struct {
	users  UserRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (d *DoMemo) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DoMemo")
	defer span.End()
	co, ok := cmd.(DoMemoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DoMemoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	m, err := findOwnMemo(ctx, d.memos, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkExpectedDueOn(m, co.ExpectedDueOn); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, d.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	today := care.DateOf(now)
	doneOn := today
	if co.DoneOn != "" {
		if doneOn, err = care.ParseDate(co.DoneOn); err != nil {
			return nil, recordError(span, memo.ErrInvalidDoneOn)
		}
	}
	done, finished, err := m.Do(co.DoneID, doneOn, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Bool("memo.finished", finished))
	if err = d.memos.Complete(ctx, m, done, finished); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo done")
	return nil, nil
}

func NewDoMemo(users UserRepository, memos MemoRepository, tracer trace.Tracer) *DoMemo {
	return &DoMemo{users: users, memos: memos, tracer: tracer}
}
