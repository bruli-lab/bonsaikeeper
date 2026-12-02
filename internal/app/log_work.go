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
	treeIDs := uniqueTrees(co.Input.TreeIDs)
	span.SetAttributes(attribute.Int("work.trees", len(treeIDs)), attribute.String("user.id", co.OwnerID.String()))
	details, err := co.Input.parse(work.ErrInvalidDoneOn)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = l.writer.ownTrees(ctx, treeIDs, co.OwnerID, false); err != nil {
		return nil, recordError(span, err)
	}
	if err = l.writer.checkCase(ctx, co.CaseID, co.OwnerID, treeIDs); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := l.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	works := make([]*work.Work, 0, len(treeIDs))
	for _, treeID := range treeIDs {
		w, err := work.NewWork(uuid.New(), co.OwnerID, treeID, &details, today, now)
		if err != nil {
			return nil, recordError(span, err)
		}
		w.LinkCase(co.CaseID)
		works = append(works, w)
	}
	for _, w := range works {
		if err = l.writer.works.Add(ctx, w); err != nil {
			return nil, recordError(span, err)
		}
	}
	span.SetStatus(codes.Ok, "work logged")
	return nil, nil
}

func NewLogWork(users UserRepository, trees TreeRepository, cases CaseRepository, works WorkRepository, tracer trace.Tracer) *LogWork {
	return &LogWork{writer: workWriter{users: users, trees: trees, cases: cases, works: works}, tracer: tracer}
}
