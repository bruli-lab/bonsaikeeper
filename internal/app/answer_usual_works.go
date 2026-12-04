package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const AnswerUsualWorksCmdName = "answer_usual_works"

type UsualWorkChoice struct {
	TemplateID uuid.UUID
	On         string
}

type AnswerUsualWorksCmd struct {
	OwnerID uuid.UUID
	TreeID  uuid.UUID
	Plan    []UsualWorkChoice
	Decline []uuid.UUID
	At      time.Time
}

func (AnswerUsualWorksCmd) Name() string {
	return AnswerUsualWorksCmdName
}

type AnswerUsualWorks struct {
	planner templatePlanner
	tracer  trace.Tracer
}

func (a *AnswerUsualWorks) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := a.tracer.Start(ctx, "AnswerUsualWorks")
	defer span.End()
	co, ok := cmd.(AnswerUsualWorksCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(AnswerUsualWorksCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("user.id", co.OwnerID.String()), attribute.String("tree.id", co.TreeID.String()),
		attribute.Int("work_templates.planned", len(co.Plan)), attribute.Int("work_templates.declined", len(co.Decline)),
	)
	changes, err := a.changes(ctx, &co)
	if err != nil {
		return nil, recordError(span, err)
	}
	for _, c := range changes {
		if err = a.planner.save(ctx, c); err != nil {
			return nil, recordError(span, err)
		}
	}
	if len(co.Decline) > 0 {
		if err = a.planner.templates.Decline(ctx, co.OwnerID, co.TreeID, co.Decline, co.At); err != nil {
			return nil, recordError(span, err)
		}
	}
	span.SetStatus(codes.Ok, "usual works answered")
	return nil, nil
}

func (a *AnswerUsualWorks) changes(ctx context.Context, co *AnswerUsualWorksCmd) ([]templateChange, error) {
	treeIDs := []uuid.UUID{co.TreeID}
	all, err := a.planner.templates.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	templates := make([]*work.Template, 0, len(co.Plan)+len(co.Decline))
	for _, id := range append(choiceIDs(co.Plan), co.Decline...) {
		i := slices.IndexFunc(all, func(t *work.Template) bool { return t.ID() == id })
		if i < 0 {
			return nil, work.ErrTemplateNotFound
		}
		if merr := a.planner.matchingTrees(ctx, all[i], treeIDs, co.OwnerID); merr != nil {
			return nil, merr
		}
		templates = append(templates, all[i])
	}
	today, now, err := a.planner.writer.today(ctx, co.OwnerID, co.At)
	if err != nil {
		return nil, err
	}
	planned, err := a.planner.writer.planned.FindByOwner(ctx, co.OwnerID, uuid.Nil)
	if err != nil {
		return nil, err
	}
	changes := make([]templateChange, 0, len(co.Plan))
	for i, choice := range co.Plan {
		c, err := a.planner.change(templates[i], planned, &templateRequest{
			id: uuid.New(), ownerID: co.OwnerID, treeIDs: treeIDs, on: choice.On, today: today, now: now,
		})
		if err != nil {
			return nil, err
		}
		changes = append(changes, c)
	}
	return changes, nil
}

func choiceIDs(choices []UsualWorkChoice) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(choices))
	for _, c := range choices {
		ids = append(ids, c.TemplateID)
	}
	return ids
}

func NewAnswerUsualWorks(
	users UserRepository, trees TreeRepository, species SpeciesRepository, planned PlannedWorkRepository, templates WorkTemplateRepository,
	tracer trace.Tracer,
) *AnswerUsualWorks {
	return &AnswerUsualWorks{planner: newTemplatePlanner(users, trees, species, planned, templates), tracer: tracer}
}
