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

const PostponeMemoCmdName = "postpone_memo"

type PostponeMemoCmd struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	ExpectedDueOn string
	To            string
	At            time.Time
}

func (PostponeMemoCmd) Name() string {
	return PostponeMemoCmdName
}

type PostponeMemo struct {
	users  UserRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (p *PostponeMemo) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PostponeMemo")
	defer span.End()
	co, ok := cmd.(PostponeMemoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PostponeMemoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	m, err := findOwnMemo(ctx, p.memos, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkExpectedDueOn(m, co.ExpectedDueOn); err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, p.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	today := care.DateOf(now)
	to := today.AddDays(1)
	if co.To != "" {
		if to, err = care.ParseDate(co.To); err != nil {
			return nil, recordError(span, memo.ErrInvalidDueOn)
		}
	}
	if err = m.Postpone(to, today, now); err != nil {
		return nil, recordError(span, err)
	}
	if err = p.memos.Update(ctx, m); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo postponed")
	return nil, nil
}

func NewPostponeMemo(users UserRepository, memos MemoRepository, tracer trace.Tracer) *PostponeMemo {
	return &PostponeMemo{users: users, memos: memos, tracer: tracer}
}
