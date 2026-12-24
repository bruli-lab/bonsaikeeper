package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	PlanSpeciesCheckCmdName = "plan_species_check"
	SpeciesCheckDays        = 7
)

type PlanSpeciesCheckCmd struct {
	CaseID  uuid.UUID
	OwnerID uuid.UUID
	Title   string
	At      time.Time
}

func (PlanSpeciesCheckCmd) Name() string {
	return PlanSpeciesCheckCmdName
}

type PlanSpeciesCheck struct {
	users  UserRepository
	trees  TreeRepository
	cases  CaseRepository
	memos  MemoRepository
	tracer trace.Tracer
}

func (p *PlanSpeciesCheck) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PlanSpeciesCheck")
	defer span.End()
	co, ok := cmd.(PlanSpeciesCheckCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PlanSpeciesCheckCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.CaseID.String()), attribute.String("user.id", co.OwnerID.String()))
	title, err := memo.ParseTitle(co.Title)
	if err != nil {
		return nil, recordError(span, err)
	}
	c, err := findOwnCase(ctx, p.cases, co.CaseID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !c.IsOpen() {
		return nil, recordError(span, health.ErrCaseClosed)
	}
	trees, err := p.trees.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	treeIDs := sameSpeciesTrees(trees, c)
	if len(treeIDs) == 0 {
		span.SetStatus(codes.Ok, "no other trees to check")
		return nil, nil
	}
	id := speciesCheckID(c.ID())
	_, err = p.memos.FindByID(ctx, id)
	switch {
	case err == nil:
		span.SetStatus(codes.Ok, "species check already planned")
		return nil, nil
	case !errors.Is(err, memo.ErrNotFound):
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, p.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	once, err := care.NewRepeat(&care.RepeatSpec{Unit: care.Once.String()})
	if err != nil {
		return nil, recordError(span, err)
	}
	today := care.DateOf(now)
	m, err := memo.New(id, co.OwnerID, &memo.Details{Title: title}, treeIDs, once, today.AddDays(SpeciesCheckDays), today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.memos.Add(ctx, m); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("memo.trees", len(treeIDs)))
	span.SetStatus(codes.Ok, "species check planned")
	return nil, nil
}

func speciesCheckID(caseID uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(caseID, []byte("species-check"))
}

func NewPlanSpeciesCheck(users UserRepository, trees TreeRepository, cases CaseRepository, memos MemoRepository, tracer trace.Tracer) *PlanSpeciesCheck {
	return &PlanSpeciesCheck{users: users, trees: trees, cases: cases, memos: memos, tracer: tracer}
}
