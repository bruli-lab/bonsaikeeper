package care

import (
	"cmp"
	"slices"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

const (
	CopperSulphurDays = 7
	OilDays           = 21
	ClashDays         = 90
)

type Treatment struct {
	ID          uuid.UUID
	Application bool
	ProductIDs  []uuid.UUID
	Method      product.Method
	TreeIDs     []uuid.UUID
	Dates       []Date
}

func AppliedTreatment(a *Application) Treatment {
	d := a.Details()
	return Treatment{
		ID: a.ID(), Application: true, ProductIDs: ProductIDs(d.Products), Method: d.Method, TreeIDs: a.TreeIDs(), Dates: []Date{d.AppliedOn},
	}
}

func ScheduledTreatment(s *Schedule, treeIDs []uuid.UUID, today, until Date) Treatment {
	p := s.Plan()
	t := Treatment{ID: s.ID(), ProductIDs: ProductIDs(p.Products), Method: p.Method, TreeIDs: slices.Clone(treeIDs)}
	limit := daysBetween(s.DueOn(), until) + 1
	for _, d := range s.Occurrences(until, limit) {
		if d.Before(today) {
			d = today
		}
		if len(t.Dates) == 0 || t.Dates[len(t.Dates)-1] != d {
			t.Dates = append(t.Dates, d)
		}
	}
	return t
}

type Clash struct {
	On            Date
	Rotation      product.Rotation
	OtherID       uuid.UUID
	Application   bool
	OtherOn       Date
	OtherRotation product.Rotation
	TreeIDs       []uuid.UUID
	MarginDays    int
}

func FindClashes(step *Treatment, all []Treatment, rotations map[uuid.UUID]product.Rotation, today Date) []Clash {
	var out []Clash
	for i := range all {
		if c, ok := firstClash(step, &all[i], rotations, today.AddDays(ClashDays)); ok {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b Clash) int {
		return cmp.Or(a.On.value.Compare(b.On.value), a.OtherOn.value.Compare(b.OtherOn.value))
	})
	return out
}

func firstClash(step, other *Treatment, rotations map[uuid.UUID]product.Rotation, until Date) (Clash, bool) {
	if step.Method != product.Spray || other.Method != product.Spray {
		return Clash{}, false
	}
	shared := slices.DeleteFunc(slices.Clone(step.TreeIDs), func(id uuid.UUID) bool { return !slices.Contains(other.TreeIDs, id) })
	mine, theirs, margin := widestMargin(step.ProductIDs, other.ProductIDs, rotations)
	if len(shared) == 0 || margin == 0 {
		return Clash{}, false
	}
	for _, on := range step.Dates {
		if on.After(until) {
			break
		}
		if near, ok := nearest(on, other.Dates); ok && daysApart(on, near) < margin {
			return Clash{
				On: on, Rotation: mine, OtherID: other.ID, Application: other.Application, OtherOn: near, OtherRotation: theirs, TreeIDs: shared, MarginDays: margin,
			}, true
		}
	}
	return Clash{}, false
}

func widestMargin(a, b []uuid.UUID, rotations map[uuid.UUID]product.Rotation) (mine, theirs product.Rotation, margin int) {
	for _, x := range a {
		for _, y := range b {
			if m := marginDays(rotations[x], rotations[y]); m > margin {
				mine, theirs, margin = rotations[x], rotations[y], m
			}
		}
	}
	return mine, theirs, margin
}

func marginDays(a, b product.Rotation) int {
	switch {
	case a == b || a == product.NoRotation || b == product.NoRotation:
		return 0
	case a == product.Oil || b == product.Oil:
		return OilDays
	}
	return CopperSulphurDays
}

func nearest(on Date, dates []Date) (Date, bool) {
	if len(dates) == 0 {
		return Date{}, false
	}
	return slices.MinFunc(dates, func(a, b Date) int { return cmp.Compare(daysApart(on, a), daysApart(on, b)) }), true
}

func daysBetween(from, to Date) int {
	return int(to.value.Sub(from.value).Hours() / 24)
}

func daysApart(a, b Date) int {
	return max(daysBetween(a, b), daysBetween(b, a))
}

type YearCount struct {
	TreeID    uuid.UUID
	ProductID uuid.UUID
	Year      int
	Done      int
	Planned   int
	Limit     int
}

func (c *YearCount) Over() bool { return c.Done+c.Planned > c.Limit }

func CountYears(treeIDs []uuid.UUID, treatments []Treatment, limits map[uuid.UUID]int, today Date) []YearCount {
	var out []YearCount
	for i := range treatments {
		t := &treatments[i]
		for _, productID := range t.ProductIDs {
			if limits[productID] > 0 {
				out = countDates(out, t, productID, treeIDs, today)
			}
		}
	}
	thisYear := today.value.Year()
	kept := out[:0]
	for _, c := range out {
		c.Limit = limits[c.ProductID]
		if c.Year == thisYear || (c.Year == thisYear+1 && c.Over()) {
			kept = append(kept, c)
		}
	}
	slices.SortStableFunc(kept, func(a, b YearCount) int {
		return cmp.Or(
			cmp.Compare(a.Year, b.Year), cmp.Compare(slices.Index(treeIDs, a.TreeID), slices.Index(treeIDs, b.TreeID)),
			strings.Compare(a.ProductID.String(), b.ProductID.String()),
		)
	})
	return kept
}

func countDates(counts []YearCount, t *Treatment, productID uuid.UUID, treeIDs []uuid.UUID, today Date) []YearCount {
	for _, treeID := range treeIDs {
		if !slices.Contains(t.TreeIDs, treeID) {
			continue
		}
		for _, on := range t.Dates {
			year := on.value.Year()
			at := slices.IndexFunc(counts, func(c YearCount) bool { return c.TreeID == treeID && c.ProductID == productID && c.Year == year })
			if at < 0 {
				counts = append(counts, YearCount{TreeID: treeID, ProductID: productID, Year: year})
				at = len(counts) - 1
			}
			if t.Application && !on.After(today) {
				counts[at].Done++
			} else {
				counts[at].Planned++
			}
		}
	}
	return counts
}
