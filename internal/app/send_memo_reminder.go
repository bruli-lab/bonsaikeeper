package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SendMemoReminderCmdName = "send_memo_reminder"

type SendMemoReminderCmd struct {
	MemoID uuid.UUID
	Now    time.Time
}

func (SendMemoReminderCmd) Name() string {
	return SendMemoReminderCmdName
}

type SendMemoReminder struct {
	users  UserRepository
	trees  TreeRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (h *SendMemoReminder) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "SendMemoReminder")
	defer span.End()
	co, ok := cmd.(SendMemoReminderCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SendMemoReminderCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.MemoID.String()))
	m, err := h.memos.FindByID(ctx, co.MemoID)
	if err != nil {
		return nil, recordError(span, err)
	}
	slot, err := newReminderClock(h.users).slot(ctx, m, co.Now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !slot.due {
		span.SetStatus(codes.Ok, "reminder not due")
		return nil, nil
	}
	owner, reminders := slot.owner, slot.owner.Reminders()
	names, err := treeNames(ctx, h.trees, owner.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "reminder due")
	return []event.Event{MemoReminderDue{
		BasicEvent: event.NewBasicEvent(MemoReminderDueEventName, uuid.New(), m.ID().String()),
		OwnerID:    owner.ID(), Topic: reminders.Topic(), Locale: reminders.Locale(), Slot: slot.at, Memo: memoViewOf(m, names),
	}}, nil
}

func NewSendMemoReminder(users UserRepository, trees TreeRepository, memos MemoRepository, tracer trace.Tracer) *SendMemoReminder {
	return &SendMemoReminder{users: users, trees: trees, memos: memos, tracer: tracer}
}
