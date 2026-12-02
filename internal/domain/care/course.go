package care

import (
	"math"
	"slices"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

type Course struct {
	productIDs   []uuid.UUID
	method       product.Method
	applications []*Application
}

func GroupCourses(applications []*Application) []Course {
	sorted := slices.Clone(applications)
	slices.SortStableFunc(sorted, func(a, b *Application) int {
		return strings.Compare(a.details.AppliedOn.String(), b.details.AppliedOn.String())
	})
	var courses []Course
	for _, a := range sorted {
		ids := uniqueIDs(ProductIDs(a.details.Products))
		at := slices.IndexFunc(courses, func(c Course) bool { return c.method == a.details.Method && slices.Equal(c.productIDs, ids) })
		if at < 0 {
			courses = append(courses, Course{productIDs: ids, method: a.details.Method})
			at = len(courses) - 1
		}
		courses[at].applications = append(courses[at].applications, a)
	}
	return courses
}

func (c *Course) Key() string {
	parts := make([]string, 0, len(c.productIDs)+1)
	parts = append(parts, c.method.String())
	for _, id := range c.productIDs {
		parts = append(parts, id.String())
	}
	return strings.Join(parts, "|")
}

func (c *Course) ProductIDs() []uuid.UUID { return slices.Clone(c.productIDs) }

func (c *Course) Method() product.Method { return c.method }

func (c *Course) Times() int { return len(c.applications) }

func (c *Course) First() *Application { return c.applications[0] }

func (c *Course) Last() *Application { return c.applications[len(c.applications)-1] }

func (c *Course) EveryDays() int {
	if len(c.applications) < 2 {
		return 0
	}
	span := c.Last().details.AppliedOn.value.Sub(c.First().details.AppliedOn.value).Hours() / 24
	return int(math.Round(span / float64(len(c.applications)-1)))
}

func (c *Course) TreeIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, a := range c.applications {
		ids = append(ids, a.treeIDs...)
	}
	return uniqueIDs(ids)
}
