package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	FindWorkQueryName        = "find_work"
	FindPlannedWorkQueryName = "find_planned_work"
)

type FindWorkQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (FindWorkQuery) Name() string {
	return FindWorkQueryName
}

type FindWork struct {
	trees  TreeRepository
	works  WorkRepository
	tracer trace.Tracer
}

func (f *FindWork) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindWork")
	defer span.End()
	q, ok := query.(FindWorkQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindWorkQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("work.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	w, err := findOwnWork(ctx, f.works, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, f.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work found")
	return workViewOf(w, names), nil
}

func NewFindWork(trees TreeRepository, works WorkRepository, tracer trace.Tracer) *FindWork {
	return &FindWork{trees: trees, works: works, tracer: tracer}
}

type FindPlannedWorkQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (FindPlannedWorkQuery) Name() string {
	return FindPlannedWorkQueryName
}

type FindPlannedWork struct {
	trees   TreeRepository
	planned PlannedWorkRepository
	tracer  trace.Tracer
}

func (f *FindPlannedWork) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindPlannedWork")
	defer span.End()
	q, ok := query.(FindPlannedWorkQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindPlannedWorkQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("planned_work.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	p, err := findOwnPlanned(ctx, f.planned, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, f.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work found")
	return plannedViewOf(p, names), nil
}

func NewFindPlannedWork(trees TreeRepository, planned PlannedWorkRepository, tracer trace.Tracer) *FindPlannedWork {
	return &FindPlannedWork{trees: trees, planned: planned, tracer: tracer}
}
