package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListMemosQueryName = "list_memos"

type ListMemosQuery struct {
	OwnerID uuid.UUID
	TreeID  uuid.UUID
	CaseID  uuid.UUID
}

func (ListMemosQuery) Name() string {
	return ListMemosQueryName
}

type ListMemos struct {
	trees  TreeRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (l *ListMemos) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListMemos")
	defer span.End()
	q, ok := query.(ListMemosQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListMemosQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("tree.id", q.TreeID.String()), attribute.String("case.id", q.CaseID.String()))
	memos, err := l.memos.FindByOwner(ctx, q.OwnerID, q.TreeID, q.CaseID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, l.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]MemoView, 0, len(memos))
	for _, m := range memos {
		views = append(views, memoViewOf(m, names))
	}
	span.SetAttributes(attribute.Int("memos.count", len(views)))
	span.SetStatus(codes.Ok, "memos listed")
	return views, nil
}

func NewListMemos(trees TreeRepository, memos MemoRepository, tracer trace.Tracer) *ListMemos {
	return &ListMemos{trees: trees, memos: memos, tracer: tracer}
}
