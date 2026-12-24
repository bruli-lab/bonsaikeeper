package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CaseAdviceQueryName = "case_advice"

type CaseAdviceQuery struct {
	CaseID  uuid.UUID
	OwnerID uuid.UUID
	Locale  string
	At      time.Time
}

func (CaseAdviceQuery) Name() string {
	return CaseAdviceQueryName
}

type SpeciesCheckView struct {
	Trees  []NamedRef
	MemoID uuid.UUID
	DueOn  string
	DoneOn string
}

type ClashView struct {
	StepID        uuid.UUID
	On            string
	Rotation      string
	OtherID       uuid.UUID
	Application   bool
	Mixed         bool
	OtherOn       string
	OtherRotation string
	OtherProducts string
	Trees         []NamedRef
	MarginDays    int
}

type YearCountView struct {
	Tree    NamedRef
	Product NamedRef
	Year    int
	Done    int
	Planned int
	Limit   int
	Over    bool
}

type CaseAdviceView struct {
	Check   SpeciesCheckView
	Clashes []ClashView
	Years   []YearCountView
}

type CaseAdviceDeps struct {
	Users        UserRepository
	Species      SpeciesRepository
	Products     ProductRepository
	Trees        TreeRepository
	Cases        CaseRepository
	Applications ApplicationRepository
	Schedules    ScheduleRepository
	Memos        MemoRepository
	DoneMemos    DoneMemoRepository
}

type CaseAdvice struct {
	deps   CaseAdviceDeps
	tracer trace.Tracer
}

func (a *CaseAdvice) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := a.tracer.Start(ctx, "CaseAdvice")
	defer span.End()
	q, ok := query.(CaseAdviceQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(CaseAdviceQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("case.id", q.CaseID.String()), attribute.String("user.id", q.OwnerID.String()))
	c, err := findOwnCase(ctx, a.deps.Cases, q.CaseID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !c.IsOpen() {
		span.SetStatus(codes.Ok, "closed case without advice")
		return CaseAdviceView{}, nil
	}
	now, err := ownerNow(ctx, a.deps.Users, q.OwnerID, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	reader := applicationReader{species: a.deps.Species, products: a.deps.Products, trees: a.deps.Trees}
	names, err := reader.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	var v CaseAdviceView
	if v.Check, err = a.speciesCheck(ctx, c, names); err != nil {
		return nil, recordError(span, err)
	}
	if err = a.treatments(ctx, c, names, care.DateOf(now), &v); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("advice.clashes", len(v.Clashes)), attribute.Int("advice.trees_to_check", len(v.Check.Trees)))
	span.SetStatus(codes.Ok, "case advice found")
	return v, nil
}

func (a *CaseAdvice) speciesCheck(ctx context.Context, c *health.Case, names *applicationNames) (SpeciesCheckView, error) {
	v := SpeciesCheckView{Trees: names.refs(sameSpeciesTrees(names.all, c), names.trees)}
	if len(v.Trees) == 0 {
		return v, nil
	}
	id := speciesCheckID(c.ID())
	pending, err := a.deps.Memos.FindByOwner(ctx, c.OwnerID(), uuid.Nil, uuid.Nil)
	if err != nil {
		return v, err
	}
	if at := slices.IndexFunc(pending, func(m *memo.Memo) bool { return m.ID() == id }); at >= 0 {
		v.MemoID, v.DueOn = id, pending[at].DueOn().String()
		return v, nil
	}
	done, err := a.deps.DoneMemos.FindByOwner(ctx, c.OwnerID(), uuid.Nil, 0)
	if err != nil {
		return v, err
	}
	for _, d := range done {
		if d.MemoID() == id {
			v.DoneOn = max(v.DoneOn, d.DoneOn().String())
		}
	}
	return v, nil
}

func (a *CaseAdvice) treatments(ctx context.Context, c *health.Case, names *applicationNames, today care.Date, v *CaseAdviceView) error {
	schedules, err := a.deps.Schedules.FindByOwner(ctx, c.OwnerID())
	if err != nil {
		return err
	}
	applications, err := a.deps.Applications.FindByOwner(ctx, c.OwnerID(), &ApplicationFilter{From: firstRelevantDay(today)})
	if err != nil {
		return err
	}
	var steps []care.Treatment
	all := make([]care.Treatment, 0, len(schedules)+len(applications))
	labels := make(map[uuid.UUID]string, len(schedules)+len(applications))
	for _, app := range applications {
		t := care.AppliedTreatment(app)
		all = append(all, t)
		labels[t.ID] = names.productViews(app.Details().Products).Names()
	}
	for _, s := range schedules {
		treeIDs, _ := targetTrees(names.all, s)
		t := care.ScheduledTreatment(s, treeIDs, today, endOfNextYear(today))
		all = append(all, t)
		labels[t.ID] = names.productViews(s.Plan().Products).Names()
		if s.CaseID() == c.ID() {
			steps = append(steps, t)
		}
	}
	rotations, limits := productRules(names.products)
	for i := range steps {
		clashes := care.FindClashes(&steps[i], all, rotations, today)
		for j := range clashes {
			clash := &clashes[j]
			v.Clashes = append(v.Clashes, ClashView{
				StepID: steps[i].ID, On: clash.On.String(), Rotation: clash.Rotation.String(), OtherID: clash.OtherID, Application: clash.Application,
				Mixed: clash.OtherID == steps[i].ID, OtherOn: clash.OtherOn.String(), OtherRotation: clash.OtherRotation.String(),
				OtherProducts: labels[clash.OtherID], Trees: names.refs(clash.TreeIDs, names.trees), MarginDays: clash.MarginDays,
			})
		}
	}
	for _, count := range care.CountYears(activeCaseTrees(names.all, c), all, limits, today) {
		v.Years = append(v.Years, YearCountView{
			Tree:    NamedRef{ID: count.TreeID, Name: names.trees[count.TreeID]},
			Product: NamedRef{ID: count.ProductID, Name: names.products[count.ProductID].Details().Name.String()},
			Year:    count.Year, Done: count.Done, Planned: count.Planned, Limit: count.Limit, Over: count.Over(),
		})
	}
	return nil
}

func firstRelevantDay(today care.Date) care.Date {
	start := care.DateOf(time.Date(today.Time().Year(), time.January, 1, 0, 0, 0, 0, time.UTC))
	if margin := today.AddDays(-care.OilDays); margin.Before(start) {
		return margin
	}
	return start
}

func endOfNextYear(today care.Date) care.Date {
	return care.DateOf(time.Date(today.Time().Year()+1, time.December, 31, 0, 0, 0, 0, time.UTC))
}

func productRules(products map[uuid.UUID]*product.Product) (rotations map[uuid.UUID]product.Rotation, limits map[uuid.UUID]int) {
	rotations, limits = make(map[uuid.UUID]product.Rotation, len(products)), make(map[uuid.UUID]int, len(products))
	for id, p := range products {
		d := p.Details()
		rotations[id], limits[id] = d.Rotation, d.YearlyLimit.Int()
	}
	return rotations, limits
}

func activeCaseTrees(trees []*tree.Tree, c *health.Case) []uuid.UUID {
	return slices.DeleteFunc(c.TreeIDs(), func(id uuid.UUID) bool {
		return !slices.ContainsFunc(trees, func(t *tree.Tree) bool { return t.ID() == id && t.IsActive() })
	})
}

func sameSpeciesTrees(trees []*tree.Tree, c *health.Case) []uuid.UUID {
	var speciesIDs, out []uuid.UUID
	for _, t := range trees {
		if c.Includes(t.ID()) {
			speciesIDs = append(speciesIDs, t.Details().SpeciesID)
		}
	}
	for _, t := range trees {
		if t.IsActive() && !c.Includes(t.ID()) && slices.Contains(speciesIDs, t.Details().SpeciesID) {
			out = append(out, t.ID())
		}
	}
	return out
}

func NewCaseAdvice(deps *CaseAdviceDeps, tracer trace.Tracer) *CaseAdvice {
	return &CaseAdvice{deps: *deps, tracer: tracer}
}
