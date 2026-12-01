package care_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var later = time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC)

func date(t *testing.T, value string) care.Date {
	t.Helper()
	d, err := care.ParseDate(value)
	require.NoError(t, err)
	return d
}

func repeat(t *testing.T, unit string, every int) care.Repeat {
	t.Helper()
	r, err := care.NewRepeat(unit, every)
	require.NoError(t, err)
	return r
}

func validPlan() care.Plan {
	return fixtures.ScheduleBuilder{}.Build().Plan()
}

func TestNewRepeat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		unit          string
		every         int
		expectedErr   error
		expectedUnit  care.Unit
		expectedEvery int
	}{
		{name: "an unknown unit", unit: "day", every: 1, expectedErr: care.ErrInvalidRepeat},
		{name: "no unit", every: 1, expectedErr: care.ErrInvalidRepeat},
		{name: "every zero weeks", unit: "week", expectedErr: care.ErrInvalidRepeat},
		{name: "every 100 months", unit: "month", every: 100, expectedErr: care.ErrInvalidRepeat},
		{name: "a one-off", unit: "once", every: 7, expectedUnit: care.Once},
		{name: "every 2 weeks", unit: "week", every: 2, expectedUnit: care.Weeks, expectedEvery: 2},
		{name: "every 99 years", unit: "year", every: 99, expectedUnit: care.Years, expectedEvery: 99},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewRepeat is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			r, err := care.NewRepeat(tt.unit, tt.every)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedUnit, r.Unit())
			require.Equal(t, tt.expectedEvery, r.Every())
			require.Equal(t, tt.expectedUnit == care.Once, r.IsOnce())
		})
	}
}

func TestNewSchedule(t *testing.T) {
	t.Parallel()
	owner := uuid.New()
	with := func(change func(p *care.Plan)) care.Plan {
		p := validPlan()
		change(&p)
		return p
	}
	tests := []struct {
		name        string
		owner       uuid.UUID
		plan        care.Plan
		species     []uuid.UUID
		noRepeat    bool
		nextOn      string
		expectedErr error
	}{
		{name: "no owner", plan: validPlan(), species: []uuid.UUID{juniper}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidOwner},
		{
			name: "no product", owner: owner, plan: with(func(p *care.Plan) { p.ProductID = uuid.Nil }),
			species: []uuid.UUID{juniper}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidProduct,
		},
		{
			name: "an unknown method", owner: owner, plan: with(func(p *care.Plan) { p.Method = "injection" }),
			species: []uuid.UUID{juniper}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidMethod,
		},
		{name: "no repetition", owner: owner, plan: validPlan(), species: []uuid.UUID{juniper}, noRepeat: true, nextOn: "2026-12-05", expectedErr: care.ErrInvalidRepeat},
		{name: "no date", owner: owner, plan: validPlan(), species: []uuid.UUID{juniper}, expectedErr: care.ErrInvalidNextOn},
		{name: "no species", owner: owner, plan: validPlan(), species: []uuid.UUID{uuid.Nil}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidSpecies},
		{name: "a past date", owner: owner, plan: validPlan(), species: []uuid.UUID{olive, juniper, olive}, nextOn: "2026-11-01"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewSchedule is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			var r care.Repeat
			if !tt.noRepeat {
				r = repeat(t, "month", 1)
			}
			var nextOn care.Date
			if tt.nextOn != "" {
				nextOn = date(t, tt.nextOn)
			}

			s, err := care.NewSchedule(uuid.New(), tt.owner, &tt.plan, tt.species, r, nextOn, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.True(t, s.OwnedBy(owner))
			require.Equal(t, tt.plan, s.Plan())
			require.ElementsMatch(t, []uuid.UUID{juniper, olive}, s.SpeciesIDs())
			require.Equal(t, nextOn, s.StartOn())
			require.Equal(t, nextOn, s.NextOn())
			require.Equal(t, nextOn, s.DueOn())
			require.True(t, s.PostponedTo().IsZero())
			require.False(t, s.Paused())
			require.Equal(t, now, s.CreatedAt())
			require.Equal(t, now, s.UpdatedAt())
		})
	}
}

func TestSchedule_Do(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		schedule         fixtures.ScheduleBuilder
		unit             string
		every            int
		doneOn           string
		expectedErr      error
		expectedFinished bool
		expectedNextOn   string
	}{
		{name: "a date after today", schedule: fixtures.ScheduleBuilder{}, doneOn: "2027-03-11", expectedErr: care.ErrInvalidAppliedOn},
		{name: "no date", schedule: fixtures.ScheduleBuilder{}, expectedErr: care.ErrInvalidAppliedOn},
		{name: "a one-off schedule", schedule: fixtures.ScheduleBuilder{}, unit: "once", doneOn: "2026-12-05", expectedFinished: true, expectedNextOn: "2026-12-05"},
		{name: "every 2 weeks done on its day", schedule: fixtures.ScheduleBuilder{}, doneOn: "2026-12-05", expectedNextOn: "2026-12-19"},
		{name: "every 2 weeks done before its day", schedule: fixtures.ScheduleBuilder{}, doneOn: "2026-12-01", expectedNextOn: "2026-12-19"},
		{name: "every 2 weeks done 3 days late", schedule: fixtures.ScheduleBuilder{}, doneOn: "2026-12-08", expectedNextOn: "2026-12-19"},
		{name: "every 2 weeks done after missing two", schedule: fixtures.ScheduleBuilder{}, doneOn: "2027-01-02", expectedNextOn: "2027-01-16"},
		{name: "a postponed schedule", schedule: fixtures.ScheduleBuilder{PostponedTo: new("2026-12-10")}, doneOn: "2026-12-10", expectedNextOn: "2026-12-19"},
		{
			name: "every month from the 31st in February", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-01-31"), NextOn: new("2026-01-31")},
			unit: "month", every: 1, doneOn: "2026-01-31", expectedNextOn: "2026-02-28",
		},
		{
			name: "every month from the 31st after February", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-01-31"), NextOn: new("2026-02-28")},
			unit: "month", every: 1, doneOn: "2026-03-02", expectedNextOn: "2026-03-31",
		},
		{
			name: "every 3 months done much later", schedule: fixtures.ScheduleBuilder{StartOn: new("2025-01-15"), NextOn: new("2025-04-15")},
			unit: "month", every: 3, doneOn: "2027-03-01", expectedNextOn: "2027-04-15",
		},
		{
			name: "every year from the 29th of February", schedule: fixtures.ScheduleBuilder{StartOn: new("2024-02-29"), NextOn: new("2024-02-29")},
			unit: "year", every: 1, doneOn: "2024-02-29", expectedNextOn: "2025-02-28",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Do method is called,
		then it moves the next date by the repetition`, func(t *testing.T) {
			t.Parallel()
			if tt.unit != "" {
				tt.schedule.Repeat = new(repeat(t, tt.unit, tt.every))
			}
			s := tt.schedule.Build()
			var doneOn care.Date
			if tt.doneOn != "" {
				doneOn = date(t, tt.doneOn)
			}

			finished, err := s.Do(doneOn, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedFinished, finished)
			require.Equal(t, tt.expectedNextOn, s.NextOn().String())
			require.Equal(t, tt.expectedNextOn, s.DueOn().String())
			require.True(t, s.PostponedTo().IsZero())
			require.Equal(t, later, s.UpdatedAt())
		})
	}
}

func TestSchedule_Postpone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		to                string
		expectedErr       error
		expectedPostponed string
		expectedDueOn     string
	}{
		{name: "no date", expectedErr: care.ErrInvalidNextOn},
		{name: "a date before today", to: "2026-12-02", expectedErr: care.ErrInvalidNextOn},
		{name: "today", to: "2026-12-03", expectedPostponed: "2026-12-03", expectedDueOn: "2026-12-03"},
		{name: "a later date", to: "2026-12-12", expectedPostponed: "2026-12-12", expectedDueOn: "2026-12-12"},
		{name: "the scheduled date", to: "2026-12-05", expectedDueOn: "2026-12-05"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Postpone method is called,
		then it changes only the due date`, func(t *testing.T) {
			t.Parallel()
			s := fixtures.ScheduleBuilder{PostponedTo: new("2026-12-07")}.Build()
			var to care.Date
			if tt.to != "" {
				to = date(t, tt.to)
			}

			err := s.Postpone(to, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, "2026-12-07", s.DueOn().String())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedPostponed, s.PostponedTo().String())
			require.Equal(t, tt.expectedDueOn, s.DueOn().String())
			require.Equal(t, "2026-12-05", s.NextOn().String())
			require.Equal(t, now, s.UpdatedAt())
		})
	}
}

func TestSchedule_Update(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		plan              care.Plan
		species           []uuid.UUID
		unit              string
		every             int
		nextOn            string
		expectedErr       error
		expectedStartOn   string
		expectedNextOn    string
		expectedPostponed string
	}{
		{
			name: "the same repetition and due date", plan: validPlan(), species: []uuid.UUID{olive}, unit: "month", every: 1, nextOn: "2027-03-12",
			expectedStartOn: "2027-01-31", expectedNextOn: "2027-02-28", expectedPostponed: "2027-03-12",
		},
		{
			name: "another due date", plan: validPlan(), species: []uuid.UUID{olive}, unit: "month", every: 1, nextOn: "2027-03-15",
			expectedStartOn: "2027-03-15", expectedNextOn: "2027-03-15",
		},
		{
			name: "another repetition", plan: validPlan(), species: []uuid.UUID{olive}, unit: "week", every: 1, nextOn: "2027-03-12",
			expectedStartOn: "2027-03-12", expectedNextOn: "2027-03-12",
		},
		{name: "no species", plan: validPlan(), unit: "week", every: 1, nextOn: "2027-03-12", expectedErr: care.ErrInvalidSpecies},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Update method is called,
		then it keeps the rhythm only when the dates do not change`, func(t *testing.T) {
			t.Parallel()
			s := fixtures.ScheduleBuilder{Repeat: new(repeat(t, "month", 1)), StartOn: new("2027-01-31"), NextOn: new("2027-02-28"), PostponedTo: new("2027-03-12")}.Build()
			tt.plan.Method = product.Watering

			err := s.Update(&tt.plan, tt.species, repeat(t, tt.unit, tt.every), date(t, tt.nextOn), later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, product.Spray, s.Plan().Method)
				require.Equal(t, "2027-03-12", s.DueOn().String())
				return
			}
			require.NoError(t, err)
			require.Equal(t, product.Watering, s.Plan().Method)
			require.Equal(t, []uuid.UUID{olive}, s.SpeciesIDs())
			require.Equal(t, tt.expectedStartOn, s.StartOn().String())
			require.Equal(t, tt.expectedNextOn, s.NextOn().String())
			require.Equal(t, tt.expectedPostponed, s.PostponedTo().String())
			require.Equal(t, later, s.UpdatedAt())
		})
	}
}

func TestSchedule_SetPaused(t *testing.T) {
	t.Parallel()
	t.Run(`Given a schedule,
	when it is paused and resumed,
	then it keeps its dates`, func(t *testing.T) {
		t.Parallel()
		s := fixtures.ScheduleBuilder{}.Build()

		s.SetPaused(true, now)
		require.True(t, s.Paused())
		s.SetPaused(false, later)

		require.False(t, s.Paused())
		require.Equal(t, "2026-12-05", s.DueOn().String())
		require.Equal(t, later, s.UpdatedAt())
		details := s.Details(date(t, "2026-12-06"))
		require.Equal(t, "2026-12-06", details.AppliedOn.String())
		require.Equal(t, s.Plan().ProductID, details.ProductID)
	})
}
