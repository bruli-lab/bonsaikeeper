package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ProblemKnowledgeQueryName = "problem_knowledge"

type ProblemKnowledgeQuery struct {
	ProblemID uuid.UUID
	OwnerID   uuid.UUID
	Locale    string
	At        time.Time
}

func (ProblemKnowledgeQuery) Name() string {
	return ProblemKnowledgeQueryName
}

type ResultCount struct {
	Result string
	Count  int
}

type CourseView struct {
	Products      ProductDoses
	Method        string
	Times         int
	EveryDays     int
	ApplicationID uuid.UUID
}

type KnowledgeCase struct {
	Case    CaseView
	Courses []CourseView
}

type TreatmentView struct {
	Course  CourseView
	Cases   int
	Trees   int
	Worked  int
	Results []ResultCount
}

type SpeciesCount struct {
	Name  string
	Trees int
}

type KnowledgeView struct {
	ProblemID  uuid.UUID
	Open       int
	Closed     []KnowledgeCase
	Treatments []TreatmentView
	Untreated  []ResultCount
	Species    []SpeciesCount
}

type ProblemKnowledge struct {
	cases        caseReader
	applications applicationReader
	tracer       trace.Tracer
}

type treatmentTally struct {
	view    TreatmentView
	results map[string]int
	closed  string
}

func (p *ProblemKnowledge) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := p.tracer.Start(ctx, "ProblemKnowledge")
	defer span.End()
	q, ok := query.(ProblemKnowledgeQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ProblemKnowledgeQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("problem.id", q.ProblemID.String()), attribute.String("user.id", q.OwnerID.String()))
	if _, err := findVisibleProblem(ctx, p.cases.problems, q.ProblemID, q.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	cases, err := p.cases.cases.FindByOwner(ctx, q.OwnerID, uuid.Nil)
	if err != nil {
		return nil, recordError(span, err)
	}
	applications, err := p.applications.applications.FindByOwner(ctx, q.OwnerID, &ApplicationFilter{})
	if err != nil {
		return nil, recordError(span, err)
	}
	caseNames, err := p.cases.names(ctx, q.OwnerID, q.Locale, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	appNames, err := p.applications.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	k := knowledge{cases: caseNames, applications: appNames, tallies: map[string]*treatmentTally{}, species: map[string]int{}, untreated: map[string]int{}}
	view := KnowledgeView{ProblemID: q.ProblemID}
	for _, c := range cases {
		if !c.OwnedBy(q.OwnerID) || c.Diagnosis().ProblemID != q.ProblemID {
			continue
		}
		if c.IsOpen() {
			view.Open++
			continue
		}
		view.Closed = append(view.Closed, k.closedCase(c, linkedTo(applications, c.ID())))
	}
	slices.SortStableFunc(view.Closed, func(a, b KnowledgeCase) int { return strings.Compare(b.Case.ClosedOn, a.Case.ClosedOn) })
	view.Treatments, view.Untreated, view.Species = k.treatments(), resultCounts(k.untreated), k.speciesCounts()
	span.SetAttributes(attribute.Int("cases.closed", len(view.Closed)), attribute.Int("treatments.count", len(view.Treatments)))
	span.SetStatus(codes.Ok, "knowledge built")
	return view, nil
}

func linkedTo(applications []*care.Application, caseID uuid.UUID) []*care.Application {
	var linked []*care.Application
	for _, a := range applications {
		if a.CaseID() == caseID {
			linked = append(linked, a)
		}
	}
	return linked
}

type knowledge struct {
	cases        *caseNames
	applications *applicationNames
	tallies      map[string]*treatmentTally
	species      map[string]int
	untreated    map[string]int
}

func (k *knowledge) closedCase(c *health.Case, applications []*care.Application) KnowledgeCase {
	kc := KnowledgeCase{Case: k.cases.view(c)}
	results := map[uuid.UUID]string{}
	for _, t := range kc.Case.Trees {
		results[t.ID] = t.Result
		k.species[t.Species]++
	}
	courses := care.GroupCourses(applications)
	if len(courses) == 0 {
		for _, t := range kc.Case.Trees {
			k.untreated[t.Result]++
		}
	}
	for i := range courses {
		course := &courses[i]
		cv := k.courseView(course)
		kc.Courses = append(kc.Courses, cv)
		k.tally(course, &cv, results, kc.Case.ClosedOn)
	}
	return kc
}

func (k *knowledge) courseView(c *care.Course) CourseView {
	last := c.Last()
	d := last.Details()
	return CourseView{Products: k.applications.productViews(d.Products), Method: d.Method.String(), Times: c.Times(), EveryDays: c.EveryDays(), ApplicationID: last.ID()}
}

func (k *knowledge) tally(c *care.Course, cv *CourseView, results map[uuid.UUID]string, closedOn string) {
	t, found := k.tallies[c.Key()]
	if !found {
		t = &treatmentTally{results: map[string]int{}}
		k.tallies[c.Key()] = t
	}
	t.view.Cases++
	if closedOn >= t.closed {
		t.view.Course, t.closed = *cv, closedOn
	}
	for _, id := range c.TreeIDs() {
		result, ok := results[id]
		if !ok {
			continue
		}
		t.view.Trees++
		t.results[result]++
		if result == health.Cured.String() || result == health.Improved.String() {
			t.view.Worked++
		}
	}
}

func (k *knowledge) treatments() []TreatmentView {
	views := make([]TreatmentView, 0, len(k.tallies))
	for _, t := range k.tallies {
		t.view.Results = resultCounts(t.results)
		views = append(views, t.view)
	}
	slices.SortFunc(views, func(a, b TreatmentView) int {
		if diff := b.Worked*max(a.Trees, 1) - a.Worked*max(b.Trees, 1); diff != 0 {
			return diff
		}
		if a.Trees != b.Trees {
			return b.Trees - a.Trees
		}
		return k.applications.collator.CompareString(a.Course.Products.Names(), b.Course.Products.Names())
	})
	return views
}

func resultCounts(counts map[string]int) []ResultCount {
	var out []ResultCount
	for _, r := range health.Results {
		if n := counts[r.String()]; n > 0 {
			out = append(out, ResultCount{Result: r.String(), Count: n})
		}
	}
	return out
}

func (k *knowledge) speciesCounts() []SpeciesCount {
	out := make([]SpeciesCount, 0, len(k.species))
	for name, n := range k.species {
		out = append(out, SpeciesCount{Name: name, Trees: n})
	}
	slices.SortFunc(out, func(a, b SpeciesCount) int {
		if a.Trees != b.Trees {
			return b.Trees - a.Trees
		}
		return k.applications.collator.CompareString(a.Name, b.Name)
	})
	return out
}

func NewProblemKnowledge(
	users UserRepository, speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, problems ProblemRepository,
	cases CaseRepository, applications ApplicationRepository, tracer trace.Tracer,
) *ProblemKnowledge {
	return &ProblemKnowledge{
		cases:        caseReader{users: users, species: speciesRepo, trees: trees, problems: problems, cases: cases},
		applications: applicationReader{species: speciesRepo, products: products, trees: trees, applications: applications},
		tracer:       tracer,
	}
}
