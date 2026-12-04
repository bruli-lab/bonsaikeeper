package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const PlanFromTemplateCmdName = "plan_from_template"

type PlanFromTemplateCmd struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	TemplateID uuid.UUID
	TreeIDs    []uuid.UUID
	On         string
	At         time.Time
}

func (PlanFromTemplateCmd) Name() string {
	return PlanFromTemplateCmdName
}

type PlanFromTemplate struct {
	writer    workWriter
	species   SpeciesRepository
	templates WorkTemplateRepository
	tracer    trace.Tracer
}

func (p *PlanFromTemplate) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := p.tracer.Start(ctx, "PlanFromTemplate")
	defer span.End()
	co, ok := cmd.(PlanFromTemplateCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(PlanFromTemplateCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("work_template.id", co.TemplateID.String()), attribute.Int("planned_work.trees", len(co.TreeIDs)),
		attribute.String("user.id", co.OwnerID.String()),
	)
	tmpl, err := findTemplate(ctx, p.templates, co.TemplateID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.matchingTrees(ctx, tmpl, co.TreeIDs, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := p.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	planned, err := p.writer.planned.FindByOwner(ctx, co.OwnerID, uuid.Nil)
	if err != nil {
		return nil, recordError(span, err)
	}
	if existing := templatePlan(planned, tmpl.ID()); existing != nil {
		if err = existing.AddTrees(co.TreeIDs, now); err != nil {
			return nil, recordError(span, err)
		}
		if err = p.writer.planned.Update(ctx, existing); err != nil {
			return nil, recordError(span, err)
		}
		span.SetStatus(codes.Ok, "trees joined the planned work")
		return nil, nil
	}
	plan, err := p.newPlan(&co, tmpl, today, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.writer.planned.Add(ctx, plan); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work planned from the template")
	return nil, nil
}

func (p *PlanFromTemplate) matchingTrees(ctx context.Context, tmpl *work.Template, treeIDs []uuid.UUID, ownerID uuid.UUID) error {
	if err := p.writer.ownTrees(ctx, treeIDs, ownerID, true); err != nil {
		return err
	}
	for _, treeID := range treeIDs {
		t, err := p.writer.ownTree(ctx, treeID, ownerID)
		if err != nil {
			return err
		}
		s, err := p.species.FindByID(ctx, t.Details().SpeciesID)
		if err != nil {
			return err
		}
		if !tmpl.Matches(s.Details().ScientificName.String()) {
			return work.ErrTemplateNotForTree
		}
	}
	return nil
}

func (p *PlanFromTemplate) newPlan(co *PlanFromTemplateCmd, tmpl *work.Template, today care.Date, now time.Time) (*work.Planned, error) {
	input := WorkInput{TreeIDs: co.TreeIDs, Kind: tmpl.Kind().String(), On: co.On}
	details, err := input.parse(work.ErrInvalidDueOn)
	if err != nil {
		return nil, err
	}
	plan, err := work.NewPlanned(co.ID, co.OwnerID, co.TreeIDs, &details, today, now)
	if err != nil {
		return nil, err
	}
	plan.SetYearly(true)
	plan.FromTemplate(tmpl.ID())
	return plan, nil
}

func NewPlanFromTemplate(
	users UserRepository, trees TreeRepository, species SpeciesRepository, planned PlannedWorkRepository, templates WorkTemplateRepository,
	tracer trace.Tracer,
) *PlanFromTemplate {
	return &PlanFromTemplate{writer: workWriter{users: users, trees: trees, planned: planned}, species: species, templates: templates, tracer: tracer}
}
