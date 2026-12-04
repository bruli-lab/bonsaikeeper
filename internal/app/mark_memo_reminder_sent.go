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

const MarkMemoReminderSentCmdName = "mark_memo_reminder_sent"

type MarkMemoReminderSentCmd struct {
	MemoID uuid.UUID
	At     time.Time
}

func (MarkMemoReminderSentCmd) Name() string {
	return MarkMemoReminderSentCmdName
}

type MarkMemoReminderSent struct {
	memos  MemoRepository
	tracer trace.Tracer
}

func (m *MarkMemoReminderSent) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := m.tracer.Start(ctx, "MarkMemoReminderSent")
	defer span.End()
	co, ok := cmd.(MarkMemoReminderSentCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(MarkMemoReminderSentCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", co.MemoID.String()))
	if err := m.memos.MarkReminded(ctx, co.MemoID, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo reminder marked as sent")
	return nil, nil
}

func NewMarkMemoReminderSent(memos MemoRepository, tracer trace.Tracer) *MarkMemoReminderSent {
	return &MarkMemoReminderSent{memos: memos, tracer: tracer}
}
