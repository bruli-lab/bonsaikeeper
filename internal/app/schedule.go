package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type ScheduleInput struct {
	ProductID uuid.UUID
	Method    string
	Dose      string
	Notes     string
	NextOn    string
	Repeat    RepeatInput
}

type RepeatInput struct {
	Unit     string
	Every    int
	Weekdays []int
	MonthBy  string
	EndsOn   string
	Count    int
}

type ScheduleView struct {
	ID          uuid.UUID
	ProductID   uuid.UUID
	Product     string
	Brand       string
	Type        string
	Method      string
	Dose        string
	Notes       string
	Species     []NamedRef
	Trees       []NamedRef
	Unit        string
	Every       int
	Weekdays    []int
	MonthBy     string
	EndsOn      string
	Count       int
	StartOn     string
	NextOn      string
	DueOn       string
	PostponedTo string
	Paused      bool
}

type schedulePlan struct {
	plan   care.Plan
	repeat care.Repeat
	nextOn care.Date
}

func (in *ScheduleInput) parse() (schedulePlan, error) {
	if in.ProductID == uuid.Nil {
		return schedulePlan{}, care.ErrInvalidProduct
	}
	method, err := care.ParseMethod(in.Method)
	if err != nil {
		return schedulePlan{}, err
	}
	dose, err := care.ParseDose(in.Dose)
	if err != nil {
		return schedulePlan{}, err
	}
	notes, err := care.ParseNotes(in.Notes)
	if err != nil {
		return schedulePlan{}, err
	}
	repeat, err := in.Repeat.repeat()
	if err != nil {
		return schedulePlan{}, err
	}
	nextOn, err := care.ParseDate(in.NextOn)
	if err != nil {
		return schedulePlan{}, care.ErrInvalidNextOn
	}
	return schedulePlan{plan: care.Plan{ProductID: in.ProductID, Method: method, Dose: dose, Notes: notes}, repeat: repeat, nextOn: nextOn}, nil
}

func (in *RepeatInput) repeat() (care.Repeat, error) {
	spec := care.RepeatSpec{Unit: in.Unit, Every: in.Every, MonthBy: in.MonthBy, Count: in.Count}
	for _, wd := range in.Weekdays {
		spec.Weekdays = append(spec.Weekdays, time.Weekday(wd))
	}
	if in.EndsOn != "" {
		endsOn, err := care.ParseDate(in.EndsOn)
		if err != nil {
			return care.Repeat{}, care.ErrInvalidRepeatEnd
		}
		spec.EndsOn = endsOn
	}
	return care.NewRepeat(&spec)
}

type scheduleWriter struct {
	users     UserRepository
	products  ProductRepository
	schedules ScheduleRepository
}

func (w scheduleWriter) prepare(ctx context.Context, ownerID uuid.UUID, input *ScheduleInput, at time.Time) (schedulePlan, time.Time, error) {
	parsed, err := input.parse()
	if err != nil {
		return schedulePlan{}, time.Time{}, err
	}
	now, err := ownerNow(ctx, w.users, ownerID, at)
	if err != nil {
		return schedulePlan{}, time.Time{}, err
	}
	if err := checkVisibleProduct(ctx, w.products, ownerID, parsed.plan.ProductID); err != nil {
		return schedulePlan{}, time.Time{}, err
	}
	return parsed, now, nil
}

func findOwnSchedule(ctx context.Context, schedules ScheduleRepository, id, ownerID uuid.UUID) (*care.Schedule, error) {
	s, err := schedules.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !s.OwnedBy(ownerID) {
		return nil, care.ErrScheduleNotFound
	}
	return s, nil
}

type scheduleReader struct {
	names     applicationReader
	schedules ScheduleRepository
}

func (r *scheduleReader) load(ctx context.Context, ownerID uuid.UUID, locale string) (*applicationNames, error) {
	return r.names.names(ctx, ownerID, locale)
}

func (n *applicationNames) scheduleView(s *care.Schedule) ScheduleView {
	p := s.Plan()
	r := s.Repeat()
	v := ScheduleView{
		ID: s.ID(), ProductID: p.ProductID, Method: p.Method.String(), Dose: p.Dose.String(), Notes: p.Notes.String(),
		Species: n.refs(s.SpeciesIDs(), n.species), Unit: r.Unit().String(), Every: r.Every(), MonthBy: r.MonthBy().String(),
		EndsOn: r.EndsOn().String(), Count: r.Count(), StartOn: s.StartOn().String(), NextOn: s.NextOn().String(), DueOn: s.DueOn().String(),
		PostponedTo: s.PostponedTo().String(), Paused: s.Paused(),
	}
	for _, wd := range r.Weekdays(s.StartOn()) {
		v.Weekdays = append(v.Weekdays, int(wd))
	}
	var treeIDs []uuid.UUID
	for _, id := range s.SpeciesIDs() {
		treeIDs = append(treeIDs, n.active[id]...)
	}
	v.Trees = n.refs(treeIDs, n.trees)
	if pr, ok := n.products[p.ProductID]; ok {
		pd := pr.Details()
		v.Product, v.Brand, v.Type = pd.Name.String(), pd.Brand.String(), pd.Type.String()
	}
	return v
}

func (n *applicationNames) sortSchedules(views []ScheduleView) {
	slices.SortFunc(views, func(a, b ScheduleView) int {
		switch {
		case a.Paused != b.Paused:
			if a.Paused {
				return 1
			}
			return -1
		case a.DueOn != b.DueOn:
			return strings.Compare(a.DueOn, b.DueOn)
		}
		return n.collator.CompareString(a.Product, b.Product)
	})
}
