package care_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	sulphur = uuid.MustParse("e5e5e5e5-0000-4000-8000-000000000001")
	copper  = uuid.MustParse("e5e5e5e5-0000-4000-8000-000000000002")
)

func applied(on string, method product.Method, trees []uuid.UUID, products ...uuid.UUID) *care.Application {
	doses := make([]care.ProductDose, 0, len(products))
	for _, id := range products {
		doses = append(doses, fixtures.ProductDose(id, "3 ml/L"))
	}
	return fixtures.ApplicationBuilder{ID: new(uuid.New()), AppliedOn: &on, Method: &method, Products: &doses, TreeIDs: &trees}.Build()
}

func TestGroupCourses(t *testing.T) {
	t.Parallel()
	type course struct {
		times, every int
		first        string
		trees        []uuid.UUID
	}
	tests := []struct {
		name         string
		applications []*care.Application
		expected     []course
	}{
		{name: "no applications"},
		{
			name:         "one application",
			applications: []*care.Application{applied("2026-06-01", product.Spray, []uuid.UUID{bigTree}, sulphur)},
			expected:     []course{{times: 1, first: "2026-06-01", trees: []uuid.UUID{bigTree}}},
		},
		{
			name: "three sprays of sulphur out of order, a copper spray and the mix in another order",
			applications: []*care.Application{
				applied("2026-06-29", product.Spray, []uuid.UUID{smallTree}, sulphur),
				applied("2026-06-01", product.Spray, []uuid.UUID{bigTree}, sulphur),
				applied("2026-06-10", product.Spray, []uuid.UUID{bigTree}, copper, sulphur),
				applied("2026-06-15", product.Spray, []uuid.UUID{bigTree}, sulphur),
				applied("2026-06-20", product.Spray, []uuid.UUID{bigTree}, sulphur, copper),
			},
			expected: []course{
				{times: 3, every: 14, first: "2026-06-01", trees: []uuid.UUID{bigTree, smallTree}},
				{times: 2, every: 10, first: "2026-06-10", trees: []uuid.UUID{bigTree}},
			},
		},
		{
			name: "the same product by another method",
			applications: []*care.Application{
				applied("2026-06-01", product.Spray, []uuid.UUID{bigTree}, sulphur),
				applied("2026-06-05", product.Watering, []uuid.UUID{bigTree}, sulphur),
			},
			expected: []course{{times: 1, first: "2026-06-01", trees: []uuid.UUID{bigTree}}, {times: 1, first: "2026-06-05", trees: []uuid.UUID{bigTree}}},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when GroupCourses function is called,
		then it returns one course per product mix and method`, func(t *testing.T) {
			t.Parallel()

			courses := care.GroupCourses(tt.applications)

			got := make([]course, 0, len(courses))
			for i := range courses {
				c := &courses[i]
				got = append(got, course{times: c.Times(), every: c.EveryDays(), first: c.First().Details().AppliedOn.String(), trees: c.TreeIDs()})
			}
			require.Len(t, got, len(tt.expected))
			if len(tt.expected) > 0 {
				require.Equal(t, tt.expected, got)
			}
			keys := map[string]bool{}
			for i := range courses {
				keys[courses[i].Key()] = true
			}
			require.Len(t, keys, len(courses))
		})
	}
}
