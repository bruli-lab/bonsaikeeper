package care_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func day(value string) care.Date { return must(care.ParseDate(value)) }

func yw(year, week int) care.YearWeek { return care.YearWeek{Year: year, Week: week} }

func TestWeekOf(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		on       string
		expected care.YearWeek
	}{
		"the first of January on a Friday":       {on: "2027-01-01", expected: yw(2027, 1)},
		"the Monday before the first of January": {on: "2026-12-28", expected: yw(2027, 1)},
		"the Sunday before that Monday":          {on: "2026-12-27", expected: yw(2026, 52)},
		"the middle of June":                     {on: "2027-06-16", expected: yw(2027, 25)},
		"the last week of a year of 53 weeks":    {on: "2028-12-31", expected: yw(2028, 53)},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when WeekOf is called,
		then it returns the week of the calendar year that holds the first of January as week 1`, func(t *testing.T) {
			t.Parallel()

			w := care.WeekOf(day(tt.on))

			require.Equal(t, tt.expected, w)
			require.False(t, care.WeekStart(w.Year, w.Week).After(day(tt.on)))
			require.True(t, care.WeekStart(w.Year, w.Week).AddDays(7).After(day(tt.on)))
		})
	}
	require.Equal(t, 52, care.WeeksInYear(2027))
	require.Equal(t, 53, care.WeeksInYear(2028))
	require.Equal(t, "2027-06-14", care.WeekStart(2027, 25).String())
}

func TestNewFeedingPlan(t *testing.T) {
	t.Parallel()
	name := must(care.ParsePlanName("Adob"))
	tests := map[string]struct {
		owner       uuid.UUID
		name        care.PlanName
		prepDay     time.Weekday
		dosing      care.Dosing
		expectedErr error
	}{
		"a valid plan":   {owner: uuid.New(), name: must(care.ParsePlanName(" Adob  setmanal ")), prepDay: time.Saturday, dosing: care.DefaultBottle()},
		"no owner":       {name: name, dosing: care.DefaultBottle(), expectedErr: care.ErrInvalidOwner},
		"no name":        {owner: uuid.New(), dosing: care.DefaultBottle(), expectedErr: care.ErrInvalidPlanName},
		"an unknown day": {owner: uuid.New(), name: name, prepDay: 7, dosing: care.DefaultBottle(), expectedErr: care.ErrInvalidPrepDay},
		"the pump":       {owner: uuid.New(), name: name, dosing: care.DefaultDosing(), expectedErr: care.ErrInvalidDosing},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when NewFeedingPlan is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			p, err := care.NewFeedingPlan(uuid.New(), tt.owner, tt.name, tt.prepDay, tt.dosing, fixtures.CreatedAt)

			require.ErrorIs(t, err, tt.expectedErr)
			if tt.expectedErr == nil {
				require.Equal(t, "Adob setmanal", p.Name().String())
				require.Equal(t, time.Saturday, p.PrepDay())
				require.Equal(t, "2026-11-30", p.StartOn().String())
				require.Empty(t, p.Bottles())
				_, ok := p.Current()
				require.False(t, ok)
			}
		})
	}
	_, err := care.ParsePlanName("   ")
	require.ErrorIs(t, err, care.ErrInvalidPlanName)
}

func TestFeedingPlan_SaveBottle(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		bottle      care.FeedingBottle
		expectedErr error
		weeks       []int
	}{
		"a new bottle on free weeks": {
			bottle: care.FeedingBottle{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(uuid.New(), "43 ml")}, Weeks: []int{6, 4, 6}},
			weeks:  []int{4, 6},
		},
		"the same bottle with other weeks": {
			bottle: care.FeedingBottle{ID: fixtures.CalciumBottleID, Products: []care.ProductDose{fixtures.ProductDose(fixtures.CalciumID, "43 ml")}, Weeks: []int{5, 10}},
			weeks:  []int{5, 10},
		},
		"a week of another bottle": {
			bottle:      care.FeedingBottle{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(uuid.New(), "8 ml")}, Weeks: []int{4, 3}},
			expectedErr: care.WeekTakenError{Week: 3},
		},
		"no weeks": {
			bottle:      care.FeedingBottle{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(uuid.New(), "8 ml")}},
			expectedErr: care.ErrNoWeeks,
		},
		"a week out of the year": {
			bottle:      care.FeedingBottle{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(uuid.New(), "8 ml")}, Weeks: []int{care.MaxPlanWeeks + 1}},
			expectedErr: care.ErrInvalidWeek,
		},
		"more liquid than the bottle": {
			bottle:      care.FeedingBottle{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(uuid.New(), "500 ml")}, Weeks: []int{4}},
			expectedErr: care.BottleOverflowError{LiquidMl: 500, BottleMl: 450},
		},
		"no products": {
			bottle:      care.FeedingBottle{ID: uuid.New(), Weeks: []int{4}},
			expectedErr: care.ErrInvalidProduct,
		},
	}
	for name, tt := range tests {
		t.Run(`Given a plan with fertiliser on weeks 1 and 3 and calcium on weeks 2 and 5 and `+name+`,
		when the bottle is saved,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.FeedingPlanBuilder{}.Build()

			err := p.SaveBottle(&tt.bottle, fixtures.CreatedAt)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved, ok := p.Bottle(tt.bottle.ID)
			require.True(t, ok)
			require.Equal(t, tt.weeks, saved.Weeks)
		})
	}
}

func TestFeedingPlan_Weeks(t *testing.T) {
	t.Parallel()
	t.Run(`Given a plan from the first week of 2027 prepared on Mondays, with fertiliser on weeks 1 and 3 and calcium on weeks 2 and 5,
	when the first week is done, the second one skipped and the third one postponed,
	then the weeks keep their dates, the agenda shows the third one on the postponed day and the plan goes on the next year`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.FeedingPlanBuilder{}.Build()
		now := time.Date(2027, time.January, 11, 10, 0, 0, 0, time.UTC)
		current, ok := p.Current()
		require.True(t, ok)
		require.Equal(t, yw(2027, 1), current.YearWeek)
		require.Equal(t, "2026-12-28", p.DueOn().String())
		require.Empty(t, p.Weeks(2026))

		details, err := p.Details(yw(2027, 1), day("2026-12-28"))
		require.NoError(t, err)
		require.Equal(t, care.Bottle, details.Method)
		require.InDelta(t, care.DefaultBottleMl, details.Dosing.BottleMl(), 1e-9)
		applicationID := uuid.New()
		require.NoError(t, p.Do(yw(2027, 1), applicationID, now))
		require.ErrorIs(t, p.Do(yw(2027, 1), uuid.New(), now), care.ErrWeekNotPending)
		require.NoError(t, p.Skip(yw(2027, 2), now))
		require.NoError(t, p.Postpone(day("2027-01-12"), now))
		require.Equal(t, "2027-01-12", p.DueOn().String())

		weeks := p.Weeks(2027)
		require.Len(t, weeks, 4)
		require.Equal(t, care.PlanWeek{
			YearWeek: yw(2027, 1), From: day("2026-12-28"), On: day("2026-12-28"), BottleID: fixtures.FertiliserBottleID, State: care.WeekDone, ApplicationID: applicationID,
		}, weeks[0])
		require.Equal(t, care.WeekSkipped, weeks[1].State)
		require.Equal(t, "2027-01-25", weeks[3].On.String())
		require.Len(t, p.Occurrences(day("2027-01-31"), 10), 2)
		occurrences := p.Occurrences(day("2028-01-31"), 10)
		require.Len(t, occurrences, 6)
		require.Equal(t, "2027-01-12", occurrences[0].On.String())
		require.Equal(t, yw(2028, 1), occurrences[2].YearWeek)
		require.Equal(t, "2027-12-27", occurrences[2].On.String())
		require.Empty(t, p.Occurrences(day("2027-01-11"), 10))

		require.NoError(t, p.Unskip(yw(2027, 2), now))
		require.Equal(t, "2027-01-04", p.DueOn().String())
		require.ErrorIs(t, p.Unskip(yw(2027, 2), now), care.ErrWeekNotPending)
		require.ErrorIs(t, p.Postpone(day("2027-01-10"), now), care.ErrInvalidNextOn)
		for _, w := range []int{2, 3, 5} {
			require.NoError(t, p.Do(yw(2027, w), uuid.New(), now))
		}
		current, ok = p.Current()
		require.True(t, ok)
		require.Equal(t, yw(2028, 1), current.YearWeek)
		_, err = p.Details(yw(2027, 4), day("2027-01-18"))
		require.ErrorIs(t, err, care.ErrWeekNotPending)

		p.SetPaused(true, now)
		_, ok = p.Current()
		require.False(t, ok)
		require.True(t, p.DueOn().IsZero())
		require.ErrorIs(t, p.Postpone(day("2028-01-01"), now), care.ErrWeekNotPending)
		require.Len(t, p.Weeks(2028), 4)
	})

	t.Run(`Given a plan prepared on Saturdays with a bottle on week 53,
	when the weeks of 2027 and 2028 are listed,
	then week 53 only exists in 2028 and every week falls on its Saturday`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.FeedingPlanBuilder{PrepDay: ptr(time.Saturday), Bottles: ptr([]care.FeedingBottle{
			{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(uuid.New(), "8 ml")}, Weeks: []int{25, 53}},
		})}.Build()

		require.Len(t, p.Weeks(2027), 1)
		require.Equal(t, "2027-06-19", p.Weeks(2027)[0].On.String())
		weeks := p.Weeks(2028)
		require.Len(t, weeks, 2)
		require.Equal(t, "2028-12-30", weeks[1].On.String())
	})
}

func TestFeedingPlan_Update(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		bottleMl    float64
		prepDay     time.Weekday
		expectedErr error
		postponed   bool
		on          string
	}{
		"a bigger bottle on the same day":     {bottleMl: 500, prepDay: time.Monday, postponed: true, on: "2026-12-28"},
		"another day drops the postponed day": {bottleMl: 450, prepDay: time.Sunday, on: "2027-01-03"},
		"a bottle smaller than the calcium":   {bottleMl: 40, prepDay: time.Monday, expectedErr: care.ErrBottleOverflow},
		"a day out of the week":               {bottleMl: 450, prepDay: -1, expectedErr: care.ErrInvalidPrepDay},
	}
	for name, tt := range tests {
		t.Run(`Given a postponed plan and `+name+`,
		when it is updated,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.FeedingPlanBuilder{PostponedTo: ptr("2026-12-29")}.Build()

			err := p.Update(p.Name(), tt.prepDay, must(care.NewBottle(tt.bottleMl)), fixtures.CreatedAt)

			require.ErrorIs(t, err, tt.expectedErr)
			if tt.expectedErr == nil {
				require.Equal(t, tt.postponed, !p.PostponedTo().IsZero())
				require.Equal(t, tt.on, p.WeekOn(yw(2027, 1)).String())
			}
		})
	}
}

func TestFeedingPlan_DeleteBottle(t *testing.T) {
	t.Parallel()
	t.Run(`Given a postponed plan with two bottles,
	when the calcium bottle is deleted twice and then the fertiliser bottle,
	then its weeks are gone, the second time it is not found and the postponed day stays only while the current week does`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.FeedingPlanBuilder{PostponedTo: ptr("2026-12-29")}.Build()

		require.NoError(t, p.DeleteBottle(fixtures.CalciumBottleID, fixtures.CreatedAt))

		require.ErrorIs(t, p.DeleteBottle(fixtures.CalciumBottleID, fixtures.CreatedAt), care.ErrBottleNotFound)
		require.Len(t, p.Weeks(2027), 2)
		require.Equal(t, "2026-12-29", p.PostponedTo().String())
		require.NoError(t, p.DeleteBottle(fixtures.FertiliserBottleID, fixtures.CreatedAt))
		require.True(t, p.PostponedTo().IsZero())
	})
}

func ptr[T any](v T) *T { return &v }

func TestFeedingPlan_ReminderSlot(t *testing.T) {
	t.Parallel()
	nine := 9 * time.Hour
	monday := time.Date(2026, time.December, 28, 9, 30, 0, 0, time.UTC)
	sent := time.Date(2026, time.December, 28, 9, 0, 0, 0, time.UTC)
	skipped := []care.WeekMark{{YearWeek: yw(2027, 1), State: care.WeekSkipped}}
	tests := []struct {
		name         string
		plan         fixtures.FeedingPlanBuilder
		reminded     time.Time
		at           time.Time
		expectedDue  bool
		expectedSlot time.Time
	}{
		{name: "a week due today not reminded", at: monday, expectedDue: true, expectedSlot: sent},
		{name: "a week due today before the reminder time", at: monday.Add(-time.Hour)},
		{name: "a week due today already reminded", reminded: sent, at: monday},
		{
			name: "a week postponed to tomorrow after its reminder, on the same day", plan: fixtures.FeedingPlanBuilder{PostponedTo: new("2026-12-29")},
			reminded: sent, at: monday,
		},
		{
			name: "a week postponed to tomorrow after its reminder, the next day", plan: fixtures.FeedingPlanBuilder{PostponedTo: new("2026-12-29")},
			reminded: sent, at: monday.AddDate(0, 0, 1), expectedDue: true, expectedSlot: sent.AddDate(0, 0, 1),
		},
		{
			name: "a skipped week reminded, before the next week", plan: fixtures.FeedingPlanBuilder{Marks: &skipped},
			reminded: sent, at: monday.AddDate(0, 0, 6),
		},
		{
			name: "a skipped week reminded, on the next week", plan: fixtures.FeedingPlanBuilder{Marks: &skipped},
			reminded: sent, at: monday.AddDate(0, 0, 7), expectedDue: true, expectedSlot: sent.AddDate(0, 0, 7),
		},
		{name: "a paused plan", plan: fixtures.FeedingPlanBuilder{Paused: new(true)}, at: monday},
		{name: "a plan without bottles", plan: fixtures.FeedingPlanBuilder{Bottles: new([]care.FeedingBottle{})}, at: monday},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ReminderSlot method is called,
		then it says whether the reminder is due and its slot`, func(t *testing.T) {
			t.Parallel()
			p := tt.plan.Build()
			p.MarkReminded(tt.reminded)

			slot, due := p.ReminderSlot(tt.at, nine)

			require.Equal(t, tt.expectedDue, due)
			require.Equal(t, tt.expectedSlot, slot)
			require.Equal(t, tt.reminded, p.RemindedAt())
		})
	}
}
