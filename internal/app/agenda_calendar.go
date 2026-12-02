package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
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
}

type AgendaCalendar struct {
	reader scheduleReader
	tracer trace.Tracer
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
	schedules, err := c.reader.schedules.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	applications, err := c.reader.names.applications.FindByOwner(ctx, q.OwnerID, &ApplicationFilter{From: from, To: to})
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := c.reader.load(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	entries := names.plannedEntries(schedules, from, to, q.ProductID)
	for _, a := range applications {
		d := a.Details()
		if d.AppliedOn.Before(from) || d.AppliedOn.After(to) || !hasProduct(d.Products, q.ProductID) {
			continue
		}
		entries = append(entries, CalendarEntry{
			On: d.AppliedOn.String(), ApplicationID: a.ID(), CaseID: a.CaseID(), Products: names.productViews(d.Products), Species: names.refs(a.SpeciesIDs(), names.species),
		})
	}
	names.sortEntries(entries)
	span.SetAttributes(attribute.Int("entries.count", len(entries)))
	span.SetStatus(codes.Ok, "calendar built")
	return entries, nil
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

func (n *applicationNames) plannedEntries(schedules []*care.Schedule, from, to care.Date, productID uuid.UUID) []CalendarEntry {
	var entries []CalendarEntry
	for _, s := range schedules {
		p := s.Plan()
		if !hasProduct(p.Products, productID) {
			continue
		}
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
		}
		return n.collator.CompareString(a.Products.Names(), b.Products.Names())
	})
}

func NewAgendaCalendar(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, schedules ScheduleRepository,
	tracer trace.Tracer,
) *AgendaCalendar {
	return &AgendaCalendar{
		reader: scheduleReader{
			names: applicationReader{species: speciesRepo, products: products, trees: trees, applications: applications}, schedules: schedules,
		},
		tracer: tracer,
	}
}
