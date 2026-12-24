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
	recobre   = uuid.MustParse("e5e5e5e5-0000-4000-8000-000000000011")
	sulfato   = uuid.MustParse("e5e5e5e5-0000-4000-8000-000000000012")
	winterOil = uuid.MustParse("e5e5e5e5-0000-4000-8000-000000000013")
	systemic  = uuid.MustParse("e5e5e5e5-0000-4000-8000-000000000014")
	rotations = map[uuid.UUID]product.Rotation{recobre: product.Copper, sulfato: product.Sulphur, winterOil: product.Oil}
)

func treatment(products, trees []uuid.UUID, dates ...string) care.Treatment {
	t := care.Treatment{ID: uuid.New(), ProductIDs: products, Method: product.Spray, TreeIDs: trees}
	for _, d := range dates {
		t.Dates = append(t.Dates, day(d))
	}
	return t
}

func TestFindClashes(t *testing.T) {
	t.Parallel()
	pine, elm := uuid.New(), uuid.New()
	both, onlyPine, onlyElm := []uuid.UUID{pine, elm}, []uuid.UUID{pine}, []uuid.UUID{elm}
	watered := treatment([]uuid.UUID{recobre}, both, "2026-12-05")
	watered.Method = product.Watering
	tests := []struct {
		name          string
		step, other   care.Treatment
		expectedOn    string
		expectedOther string
		expectedDays  int
		expectedTrees []uuid.UUID
	}{
		{
			name: "copper six days after sulphur on one shared tree",
			step: treatment([]uuid.UUID{recobre}, both, "2026-12-07"), other: treatment([]uuid.UUID{sulfato}, onlyPine, "2026-12-01"),
			expectedOn: "2026-12-07", expectedOther: "2026-12-01", expectedDays: 7, expectedTrees: onlyPine,
		},
		{
			name: "copper seven days after sulphur",
			step: treatment([]uuid.UUID{recobre}, both, "2026-12-08"), other: treatment([]uuid.UUID{sulfato}, both, "2026-12-01"),
		},
		{
			name: "oil twenty days before copper",
			step: treatment([]uuid.UUID{winterOil}, both, "2026-12-01"), other: treatment([]uuid.UUID{recobre}, both, "2026-12-21"),
			expectedOn: "2026-12-01", expectedOther: "2026-12-21", expectedDays: 21, expectedTrees: both,
		},
		{
			name: "oil twenty-one days after sulphur",
			step: treatment([]uuid.UUID{winterOil}, both, "2026-12-22"), other: treatment([]uuid.UUID{sulfato}, both, "2026-12-01"),
		},
		{
			name: "copper on the same day as copper",
			step: treatment([]uuid.UUID{recobre}, both, "2026-12-05"), other: treatment([]uuid.UUID{recobre}, both, "2026-12-05"),
		},
		{
			name: "a systemic fungicide on the same day as copper",
			step: treatment([]uuid.UUID{systemic}, both, "2026-12-05"), other: treatment([]uuid.UUID{recobre}, both, "2026-12-05"),
		},
		{
			name: "sulphur on other trees",
			step: treatment([]uuid.UUID{recobre}, onlyPine, "2026-12-05"), other: treatment([]uuid.UUID{sulfato}, onlyElm, "2026-12-05"),
		},
		{name: "copper on the roots", step: treatment([]uuid.UUID{sulfato}, both, "2026-12-05"), other: watered},
		{
			name: "the second date of a mix with sulphur near the third copper",
			step: treatment([]uuid.UUID{systemic, sulfato}, both, "2026-12-01", "2026-12-15"), other: treatment([]uuid.UUID{recobre}, both, "2026-12-10", "2026-12-17"),
			expectedOn: "2026-12-15", expectedOther: "2026-12-17", expectedDays: 7, expectedTrees: both,
		},
		{
			name: "a clash later than the days looked ahead",
			step: treatment([]uuid.UUID{recobre}, both, "2027-03-02"), other: treatment([]uuid.UUID{sulfato}, both, "2027-03-02"),
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the clashes of the step are looked for,
		then it finds the first one under the margin`, func(t *testing.T) {
			t.Parallel()

			got := care.FindClashes(&tt.step, []care.Treatment{tt.other}, rotations, day("2026-12-01"))

			if tt.expectedOn == "" {
				require.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			require.Equal(t, tt.expectedOn, got[0].On.String())
			require.Equal(t, tt.expectedOther, got[0].OtherOn.String())
			require.Equal(t, tt.expectedDays, got[0].MarginDays)
			require.Equal(t, tt.expectedTrees, got[0].TreeIDs)
			require.Equal(t, tt.other.ID, got[0].OtherID)
		})
	}

	t.Run(`Given a step that mixes copper and sulphur,
	when it is compared with itself,
	then it clashes on its first date`, func(t *testing.T) {
		t.Parallel()
		mix := treatment([]uuid.UUID{recobre, sulfato}, both, "2026-12-05", "2026-12-12")

		got := care.FindClashes(&mix, []care.Treatment{mix}, rotations, day("2026-12-01"))

		require.Len(t, got, 1)
		require.Equal(t, mix.ID, got[0].OtherID)
		require.Equal(t, "2026-12-05", got[0].OtherOn.String())
		require.Equal(t, product.Copper, got[0].Rotation)
		require.Equal(t, product.Sulphur, got[0].OtherRotation)
	})
}

func TestScheduledTreatment(t *testing.T) {
	t.Parallel()
	trees := []uuid.UUID{uuid.New()}
	tests := []struct {
		name     string
		schedule fixtures.ScheduleBuilder
		expected []care.Date
	}{
		{
			name:     "an overdue weekly schedule",
			schedule: fixtures.ScheduleBuilder{Repeat: new(fixtures.MustRepeat("week", 1)), NextOn: new("2026-11-17")},
			expected: []care.Date{day("2026-12-01"), day("2026-12-08"), day("2026-12-15")},
		},
		{name: "a paused schedule", schedule: fixtures.ScheduleBuilder{Paused: new(true)}},
		{name: "a schedule after the limit", schedule: fixtures.ScheduleBuilder{NextOn: new("2026-12-21")}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when its treatment is worked out,
		then it has the dates from today to the limit, with the late ones today`, func(t *testing.T) {
			t.Parallel()

			got := care.ScheduledTreatment(tt.schedule.Build(), trees, day("2026-12-01"), day("2026-12-20"))

			require.Equal(t, tt.expected, got.Dates)
			require.Equal(t, trees, got.TreeIDs)
			require.False(t, got.Application)
		})
	}
}

func TestCountYears(t *testing.T) {
	t.Parallel()
	t.Run(`Given applications and schedules of a limited product and another one,
	when they are counted per tree and year,
	then it tells the done and the planned ones of this year and next year only when it goes over`, func(t *testing.T) {
		t.Parallel()
		pine, elm, maple := uuid.New(), uuid.New(), uuid.New()
		applied := func(on string, trees ...uuid.UUID) care.Treatment {
			return care.AppliedTreatment(fixtures.ApplicationBuilder{ProductID: &systemic, AppliedOn: &on, TreeIDs: &trees}.Build())
		}
		treatments := []care.Treatment{
			applied("2025-12-30", pine), applied("2026-04-01", pine, elm), applied("2026-04-15", pine), applied("2026-12-20", pine),
			treatment([]uuid.UUID{systemic}, []uuid.UUID{pine}, "2026-12-10", "2027-01-10", "2027-02-10", "2027-03-10"),
			treatment([]uuid.UUID{systemic}, []uuid.UUID{elm}, "2027-01-10"),
			treatment([]uuid.UUID{recobre}, []uuid.UUID{pine, elm}, "2026-12-10"),
		}

		got := care.CountYears([]uuid.UUID{pine, elm, maple}, treatments, map[uuid.UUID]int{systemic: 2}, day("2026-12-01"))

		require.Equal(t, []care.YearCount{
			{TreeID: pine, ProductID: systemic, Year: 2026, Done: 2, Planned: 2, Limit: 2},
			{TreeID: elm, ProductID: systemic, Year: 2026, Done: 1, Limit: 2},
			{TreeID: pine, ProductID: systemic, Year: 2027, Planned: 3, Limit: 2},
		}, got)
		require.True(t, got[0].Over())
		require.False(t, got[1].Over())
	})
}
