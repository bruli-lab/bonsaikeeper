package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	AgendaCalendarQueryName = "agenda_calendar"
	MaxCalendarDays         = 62
	maxCalendarOccurrences  = 400
)

var ErrInvalidCalendarRange = errors.New("invalid calendar range")

type AgendaCalendarQuery struct {
	OwnerID   uuid.UUID
	Locale    string
	From      string
	To        string
	ProductID uuid.UUID
	TreeID    uuid.UUID
}

func (AgendaCalendarQuery) Name() string {
	return AgendaCalendarQueryName
}

type CalendarEntry struct {
	On            string
	Planned       bool
	ScheduleID    uuid.UUID
	ApplicationID uuid.UUID
	CaseID        uuid.UUID
	Products      ProductDoses
	Species       []NamedRef
	WorkID        uuid.UUID
	WorkKind      string
	Tree          NamedRef
	MemoID        uuid.UUID
	MemoTitle     string
	PlanID        uuid.UUID
	PlanWeek      int
	PlanYear      int
}

func (e *CalendarEntry) rank() int {
	switch {
	case e.MemoID != uuid.Nil:
		return 2
	case e.WorkKind != "":
		return 1
	}
	return 0
}

type AgendaCalendar struct {
	reader  scheduleReader
	works   WorkRepository
	planned PlannedWorkRepository
	memos   MemoRepository
	done    DoneMemoRepository
	plans   FeedingPlanRepository
	tracer  trace.Tracer
}

func (c *AgendaCalendar) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := c.tracer.Start(ctx, "AgendaCalendar")
	defer span.End()
	q, ok := query.(AgendaCalendarQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(AgendaCalendarQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("calendar.from", q.From), attribute.String("calendar.to", q.To))
	from, to, err := calendarRange(q.From, q.To)
	if err != nil {
		return nil, recordError(span, err)
	}
	keep, err := c.scheduleFilter(ctx, &q)
	if err != nil {
		return nil, recordError(span, err)
	}
	schedules, err := c.reader.schedules.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	applications, err := c.reader.names.applications.FindByOwner(ctx, q.OwnerID, &ApplicationFilter{From: from, To: to, TreeID: q.TreeID})
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := c.reader.load(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	entries := names.plannedEntries(schedules, from, to, keep)
	planEntries, err := c.planEntries(ctx, &q, names, from, to)
	if err != nil {
		return nil, recordError(span, err)
	}
	entries = append(entries, planEntries...)
	for _, a := range applications {
		d := a.Details()
		if d.AppliedOn.Before(from) || d.AppliedOn.After(to) || !hasProduct(d.Products, q.ProductID) || !hasTree(a.TreeIDs(), q.TreeID) {
			continue
		}
		entries = append(entries, CalendarEntry{
			On: d.AppliedOn.String(), ApplicationID: a.ID(), CaseID: a.CaseID(), Products: names.productViews(d.Products), Species: names.refs(a.SpeciesIDs(), names.species),
		})
	}
	otherEntries, err := c.otherEntries(ctx, &q, from, to)
	if err != nil {
		return nil, recordError(span, err)
	}
	entries = append(entries, otherEntries...)
	names.sortEntries(entries)
	span.SetAttributes(attribute.Int("entries.count", len(entries)))
	span.SetStatus(codes.Ok, "calendar built")
	return entries, nil
}

func (c *AgendaCalendar) otherEntries(ctx context.Context, q *AgendaCalendarQuery, from, to care.Date) ([]CalendarEntry, error) {
	if q.ProductID != uuid.Nil {
		return nil, nil
	}
	works, err := c.workEntries(ctx, q.OwnerID, q.TreeID, from, to)
	if err != nil {
		return nil, err
	}
	memos, err := c.memoEntries(ctx, q.OwnerID, q.TreeID, from, to)
	if err != nil {
		return nil, err
	}
	return append(works, memos...), nil
}

func (c *AgendaCalendar) scheduleFilter(ctx context.Context, q *AgendaCalendarQuery) (func(*care.Schedule) bool, error) {
	byProduct := func(s *care.Schedule) bool { return hasProduct(s.Plan().Products, q.ProductID) }
	if q.TreeID == uuid.Nil {
		return byProduct, nil
	}
	t, err := c.reader.names.trees.FindByID(ctx, q.TreeID)
	if err != nil {
		return nil, err
	}
	if !t.OwnedBy(q.OwnerID) {
		return nil, tree.ErrNotFound
	}
	if !t.IsActive() {
		return func(*care.Schedule) bool { return false }, nil
	}
	speciesID := t.Details().SpeciesID
	return func(s *care.Schedule) bool {
		return byProduct(s) && slices.Contains(s.SpeciesIDs(), speciesID) && (!s.IsStep() || slices.Contains(s.TreeIDs(), q.TreeID))
	}, nil
}

func (c *AgendaCalendar) planEntries(ctx context.Context, q *AgendaCalendarQuery, names *applicationNames, from, to care.Date) ([]CalendarEntry, error) {
	plans, err := c.plans.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, err
	}
	if q.TreeID != uuid.Nil {
		at := slices.IndexFunc(names.all, func(t *tree.Tree) bool { return t.ID() == q.TreeID })
		if at < 0 || !names.all[at].IsActive() {
			return nil, nil
		}
	}
	species := names.refs(names.activeSpecies(), names.species)
	var entries []CalendarEntry
	for _, p := range plans {
		for _, w := range p.Occurrences(to, maxCalendarOccurrences) {
			b, _ := p.Bottle(w.BottleID)
			if w.On.Before(from) || !hasProduct(b.Products, q.ProductID) {
				continue
			}
			entries = append(entries, CalendarEntry{
				On: w.On.String(), Planned: true, PlanID: p.ID(), PlanWeek: w.Week, PlanYear: w.Year,
				Products: names.productViews(b.Products), Species: species,
			})
		}
	}
	return entries, nil
}

func hasTree(treeIDs []uuid.UUID, treeID uuid.UUID) bool {
	return treeID == uuid.Nil || slices.Contains(treeIDs, treeID)
}

func hasTreeRef(trees []NamedRef, treeID uuid.UUID) bool {
	return treeID == uuid.Nil || slices.ContainsFunc(trees, func(t NamedRef) bool { return t.ID == treeID })
}

func (c *AgendaCalendar) workEntries(ctx context.Context, ownerID, treeID uuid.UUID, from, to care.Date) ([]CalendarEntry, error) {
	works, err := c.works.FindByOwner(ctx, ownerID, treeID)
	if err != nil {
		return nil, err
	}
	planned, err := c.planned.FindByOwner(ctx, ownerID, treeID)
	if err != nil {
		return nil, err
	}
	names, err := treeNames(ctx, c.reader.names.trees, ownerID)
	if err != nil {
		return nil, err
	}
	views := make([]WorkView, 0, len(works)+len(planned))
	for _, w := range works {
		views = append(views, workViewOf(w, names))
	}
	for _, p := range planned {
		views = append(views, plannedViewOf(p, names))
	}
	var entries []CalendarEntry
	for i := range views {
		v := &views[i]
		if v.On < from.String() || v.On > to.String() || !hasTreeRef(v.Trees, treeID) {
			continue
		}
		entries = append(entries, CalendarEntry{On: v.On, Planned: v.Planned, WorkID: v.ID, WorkKind: v.Kind, Tree: treesRef(v.Trees)})
	}
	return entries, nil
}

func (c *AgendaCalendar) memoEntries(ctx context.Context, ownerID, treeID uuid.UUID, from, to care.Date) ([]CalendarEntry, error) {
	memos, err := c.memos.FindByOwner(ctx, ownerID, treeID, uuid.Nil)
	if err != nil {
		return nil, err
	}
	done, err := c.done.FindByOwner(ctx, ownerID, uuid.Nil, 0)
	if err != nil {
		return nil, err
	}
	names, err := treeNames(ctx, c.reader.names.trees, ownerID)
	if err != nil {
		return nil, err
	}
	var entries []CalendarEntry
	for _, m := range memos {
		if !hasTree(m.TreeIDs(), treeID) {
			continue
		}
		v := memoViewOf(m, names)
		for _, on := range m.Occurrences(to, maxCalendarOccurrences) {
			if !on.Before(from) {
				entries = append(entries, CalendarEntry{On: on.String(), Planned: true, MemoID: m.ID(), MemoTitle: v.Title, CaseID: v.CaseID, Tree: treesRef(v.Trees)})
			}
		}
	}
	for _, d := range done {
		if d.DoneOn().Before(from) || d.DoneOn().After(to) || !hasTree(d.TreeIDs(), treeID) {
			continue
		}
		v := doneMemoViewOf(d, names)
		entries = append(entries, CalendarEntry{On: v.DoneOn, MemoID: d.ID(), MemoTitle: v.Title, CaseID: v.CaseID, Tree: treesRef(v.Trees)})
	}
	return entries, nil
}

func treesRef(trees []NamedRef) NamedRef {
	ref := NamedRef{Name: joinNames(trees)}
	if len(trees) == 1 {
		ref.ID = trees[0].ID
	}
	return ref
}

func calendarRange(fromValue, toValue string) (from, to care.Date, err error) {
	from, err = care.ParseDate(fromValue)
	if err != nil {
		return care.Date{}, care.Date{}, ErrInvalidCalendarRange
	}
	to, err = care.ParseDate(toValue)
	if err != nil || to.Before(from) || to.After(from.AddDays(MaxCalendarDays)) {
		return care.Date{}, care.Date{}, ErrInvalidCalendarRange
	}
	return from, to, nil
}

func hasProduct(products []care.ProductDose, productID uuid.UUID) bool {
	return productID == uuid.Nil || slices.Contains(care.ProductIDs(products), productID)
}

func (n *applicationNames) plannedEntries(schedules []*care.Schedule, from, to care.Date, keep func(*care.Schedule) bool) []CalendarEntry {
	var entries []CalendarEntry
	for _, s := range schedules {
		if !keep(s) {
			continue
		}
		p := s.Plan()
		for _, on := range s.Occurrences(to, maxCalendarOccurrences) {
			if on.Before(from) {
				continue
			}
			entries = append(entries, CalendarEntry{
				On: on.String(), Planned: true, ScheduleID: s.ID(), CaseID: s.CaseID(), Products: n.productViews(p.Products), Species: n.refs(s.SpeciesIDs(), n.species),
			})
		}
	}
	return entries
}

func (n *applicationNames) sortEntries(entries []CalendarEntry) {
	slices.SortStableFunc(entries, func(a, b CalendarEntry) int {
		switch {
		case a.On != b.On:
			return strings.Compare(a.On, b.On)
		case a.Planned != b.Planned:
			if a.Planned {
				return 1
			}
			return -1
		case a.rank() != b.rank():
			return a.rank() - b.rank()
		case a.MemoID != uuid.Nil:
			return n.collator.CompareString(a.MemoTitle, b.MemoTitle)
		case a.WorkKind != "":
			return n.collator.CompareString(a.Tree.Name, b.Tree.Name)
		}
		return n.collator.CompareString(a.Products.Names(), b.Products.Names())
	})
}

func NewAgendaCalendar(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, schedules ScheduleRepository,
	works WorkRepository, planned PlannedWorkRepository, memos MemoRepository, done DoneMemoRepository, plans FeedingPlanRepository, tracer trace.Tracer,
) *AgendaCalendar {
	return &AgendaCalendar{
		reader: scheduleReader{
			names: applicationReader{species: speciesRepo, products: products, trees: trees, applications: applications}, schedules: schedules,
		},
		works: works, planned: planned, memos: memos, done: done, plans: plans, tracer: tracer,
	}
}
