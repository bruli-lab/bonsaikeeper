package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindMemoQueryName = "find_memo"

type FindMemoQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (FindMemoQuery) Name() string {
	return FindMemoQueryName
}

type FindMemo struct {
	trees  TreeRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (f *FindMemo) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindMemo")
	defer span.End()
	q, ok := query.(FindMemoQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindMemoQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("memo.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	m, err := findOwnMemo(ctx, f.memos, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, f.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	v := memoViewOf(m, names)
	for _, d := range m.Occurrences(m.DueOn().AddDays(upcomingDays), UpcomingDates) {
		v.Upcoming = append(v.Upcoming, d.String())
	}
	span.SetStatus(codes.Ok, "memo found")
	return v, nil
}

func NewFindMemo(trees TreeRepository, memos MemoRepository, tracer trace.Tracer) *FindMemo {
	return &FindMemo{trees: trees, memos: memos, tracer: tracer}
}
