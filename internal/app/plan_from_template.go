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

type templatePlanner struct {
	writer    workWriter
	species   SpeciesRepository
	templates WorkTemplateRepository
}

type templateChange struct {
	plan  *work.Planned
	isNew bool
}

func (p *templatePlanner) matchingTrees(ctx context.Context, tmpl *work.Template, treeIDs []uuid.UUID, ownerID uuid.UUID) error {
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

type templateRequest struct {
	id      uuid.UUID
	ownerID uuid.UUID
	treeIDs []uuid.UUID
	on      string
	today   care.Date
	now     time.Time
}

func (p *templatePlanner) change(tmpl *work.Template, planned []*work.Planned, req *templateRequest) (templateChange, error) {
	if existing := templatePlan(planned, tmpl.ID()); existing != nil {
		if err := existing.AddTrees(req.treeIDs, req.now); err != nil {
			return templateChange{}, err
		}
		return templateChange{plan: existing}, nil
	}
	input := WorkInput{TreeIDs: req.treeIDs, Kind: tmpl.Kind().String(), On: req.on}
	details, err := input.parse(work.ErrInvalidDueOn)
	if err != nil {
		return templateChange{}, err
	}
	plan, err := work.NewPlanned(req.id, req.ownerID, req.treeIDs, &details, req.today, req.now)
	if err != nil {
		return templateChange{}, err
	}
	plan.SetYearly(true)
	plan.FromTemplate(tmpl.ID())
	return templateChange{plan: plan, isNew: true}, nil
}

func (p *templatePlanner) save(ctx context.Context, c templateChange) error {
	if c.isNew {
		return p.writer.planned.Add(ctx, c.plan)
	}
	return p.writer.planned.Update(ctx, c.plan)
}

type PlanFromTemplate struct {
	planner templatePlanner
	tracer  trace.Tracer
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
	tmpl, err := findTemplate(ctx, p.planner.templates, co.TemplateID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.planner.matchingTrees(ctx, tmpl, co.TreeIDs, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	today, now, err := p.planner.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	planned, err := p.planner.writer.planned.FindByOwner(ctx, co.OwnerID, uuid.Nil)
	if err != nil {
		return nil, recordError(span, err)
	}
	change, err := p.planner.change(tmpl, planned, &templateRequest{id: co.ID, ownerID: co.OwnerID, treeIDs: co.TreeIDs, on: co.On, today: today, now: now})
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.planner.save(ctx, change); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work planned from the template")
	return nil, nil
}

func newTemplatePlanner(
	users UserRepository, trees TreeRepository, species SpeciesRepository, planned PlannedWorkRepository, templates WorkTemplateRepository,
) templatePlanner {
	return templatePlanner{writer: workWriter{users: users, trees: trees, planned: planned}, species: species, templates: templates}
}

func NewPlanFromTemplate(
	users UserRepository, trees TreeRepository, species SpeciesRepository, planned PlannedWorkRepository, templates WorkTemplateRepository,
	tracer trace.Tracer,
) *PlanFromTemplate {
	return &PlanFromTemplate{planner: newTemplatePlanner(users, trees, species, planned, templates), tracer: tracer}
}
