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

const LogWorkCmdName = "log_work"

type LogWorkCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	CaseID  uuid.UUID
	Input   WorkInput
	At      time.Time
}

func (LogWorkCmd) Name() string {
	return LogWorkCmdName
}

type LogWork struct {
	writer workWriter
	tracer trace.Tracer
}

func (l *LogWork) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := l.tracer.Start(ctx, "LogWork")
	defer span.End()
	co, ok := cmd.(LogWorkCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(LogWorkCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("work.id", co.ID.String()), attribute.String("tree.id", co.Input.TreeID.String()), attribute.String("user.id", co.OwnerID.String()),
	)
	details, err := co.Input.parse(work.ErrInvalidDoneOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	if _, err = l.writer.ownTree(ctx, co.Input.TreeID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err = l.writer.checkCase(ctx, co.CaseID, co.OwnerID, co.Input.TreeID); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := l.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	w, err := work.NewWork(co.ID, co.OwnerID, co.Input.TreeID, &details, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	w.LinkCase(co.CaseID)
	if err = l.writer.works.Add(ctx, w); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work logged")
	return nil, nil
}

func NewLogWork(users UserRepository, trees TreeRepository, cases CaseRepository, works WorkRepository, tracer trace.Tracer) *LogWork {
	return &LogWork{writer: workWriter{users: users, trees: trees, cases: cases, works: works}, tracer: tracer}
}
