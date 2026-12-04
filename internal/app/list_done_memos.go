package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListDoneMemosQueryName = "list_done_memos"

type ListDoneMemosQuery struct {
	OwnerID uuid.UUID
	CaseID  uuid.UUID
	Limit   int
}

func (ListDoneMemosQuery) Name() string {
	return ListDoneMemosQueryName
}

type ListDoneMemos struct {
	trees  TreeRepository
	done   DoneMemoRepository
	tracer trace.Tracer
}

func (l *ListDoneMemos) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListDoneMemos")
	defer span.End()
	q, ok := query.(ListDoneMemosQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListDoneMemosQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("case.id", q.CaseID.String()), attribute.Int("limit", q.Limit))
	limit := q.Limit
	if limit > 0 {
		limit++
	}
	done, err := l.done.FindByOwner(ctx, q.OwnerID, q.CaseID, limit)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, l.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	view := DoneMemosView{Items: make([]DoneMemoView, 0, len(done))}
	if q.Limit > 0 && len(done) > q.Limit {
		done, view.More = done[:q.Limit], true
	}
	for _, d := range done {
		view.Items = append(view.Items, doneMemoViewOf(d, names))
	}
	span.SetAttributes(attribute.Int("done_memos.count", len(view.Items)))
	span.SetStatus(codes.Ok, "done memos listed")
	return view, nil
}

func NewListDoneMemos(trees TreeRepository, done DoneMemoRepository, tracer trace.Tracer) *ListDoneMemos {
	return &ListDoneMemos{trees: trees, done: done, tracer: tracer}
}
