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
	return repeatOf(t, &care.RepeatSpec{Unit: unit, Every: every})
}

func repeatOf(t *testing.T, spec *care.RepeatSpec) care.Repeat {
	t.Helper()
	r, err := care.NewRepeat(spec)
	require.NoError(t, err)
	return r
}

func validPlan() care.Plan {
	return fixtures.ScheduleBuilder{}.Build().Plan()
}

func TestNewRepeat(t *testing.T) {
	t.Parallel()
	start := care.DateOf(time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC))
	tests := []struct {
		name             string
		spec             care.RepeatSpec
		expectedErr      error
		expectedUnit     care.Unit
		expectedEvery    int
		expectedWeekdays []time.Weekday
		expectedMonthBy  care.MonthBy
	}{
		{name: "an unknown unit", spec: care.RepeatSpec{Unit: "hour", Every: 1}, expectedErr: care.ErrInvalidRepeat},
		{name: "no unit", spec: care.RepeatSpec{Every: 1}, expectedErr: care.ErrInvalidRepeat},
		{name: "every zero weeks", spec: care.RepeatSpec{Unit: "week"}, expectedErr: care.ErrInvalidRepeat},
		{name: "every 100 months", spec: care.RepeatSpec{Unit: "month", Every: 100}, expectedErr: care.ErrInvalidRepeat},
		{name: "weekdays of a monthly repetition", spec: care.RepeatSpec{Unit: "month", Every: 1, Weekdays: []time.Weekday{time.Monday}}, expectedErr: care.ErrInvalidRepeat},
		{name: "an unknown weekday", spec: care.RepeatSpec{Unit: "week", Every: 1, Weekdays: []time.Weekday{7}}, expectedErr: care.ErrInvalidRepeat},
		{name: "an unknown month mode", spec: care.RepeatSpec{Unit: "month", Every: 1, MonthBy: "week"}, expectedErr: care.ErrInvalidRepeat},
		{name: "a month mode of a weekly repetition", spec: care.RepeatSpec{Unit: "week", Every: 1, MonthBy: "day"}, expectedErr: care.ErrInvalidRepeat},
		{name: "a negative count", spec: care.RepeatSpec{Unit: "day", Every: 1, Count: -1}, expectedErr: care.ErrInvalidRepeatEnd},
		{name: "a count of 1000", spec: care.RepeatSpec{Unit: "day", Every: 1, Count: 1000}, expectedErr: care.ErrInvalidRepeatEnd},
		{name: "an end date and a count", spec: care.RepeatSpec{Unit: "day", Every: 1, Count: 3, EndsOn: start}, expectedErr: care.ErrInvalidRepeatEnd},
		{name: "a one-off", spec: care.RepeatSpec{Unit: "once", Every: 7, MonthBy: "x"}, expectedUnit: care.Once},
		{name: "every 10 days", spec: care.RepeatSpec{Unit: "day", Every: 10}, expectedUnit: care.Days, expectedEvery: 10},
		{
			name: "every 2 weeks without weekdays",
			spec: care.RepeatSpec{
				Unit:  "week",
				Every: 2,
			},
			expectedUnit:     care.Weeks,
			expectedEvery:    2,
			expectedWeekdays: []time.Weekday{time.Saturday},
		},
		{
			name: "every week on Sunday and Monday", spec: care.RepeatSpec{Unit: "week", Every: 1, Weekdays: []time.Weekday{time.Sunday, time.Monday, time.Sunday}},
			expectedUnit: care.Weeks, expectedEvery: 1, expectedWeekdays: []time.Weekday{time.Monday, time.Sunday},
		},
		{name: "every month", spec: care.RepeatSpec{Unit: "month", Every: 1}, expectedUnit: care.Months, expectedEvery: 1, expectedMonthBy: care.ByDay},
		{
			name: "every month by weekday",
			spec: care.RepeatSpec{
				Unit:    "month",
				Every:   1,
				MonthBy: "weekday",
			},
			expectedUnit:    care.Months,
			expectedEvery:   1,
			expectedMonthBy: care.ByWeekday,
		},
		{name: "every 99 years 3 times", spec: care.RepeatSpec{Unit: "year", Every: 99, Count: 3}, expectedUnit: care.Years, expectedEvery: 99},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewRepeat is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			r, err := care.NewRepeat(&tt.spec)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedUnit, r.Unit())
			require.Equal(t, tt.expectedEvery, r.Every())
			require.Equal(t, tt.expectedWeekdays, r.Weekdays(start))
			require.Equal(t, tt.expectedMonthBy, r.MonthBy())
			require.Equal(t, tt.expectedUnit == care.Once, r.IsOnce())
			if !r.IsOnce() {
				require.Equal(t, tt.spec.Count, r.Count())
				require.Equal(t, tt.spec.EndsOn, r.EndsOn())
			}
		})
	}
}

func TestRepeat_Validate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		spec        care.RepeatSpec
		start       string
		expectedErr error
	}{
		{
			name: "an end before the start",
			spec: care.RepeatSpec{
				Unit:   "week",
				Every:  1,
				EndsOn: care.DateOf(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)),
			},
			start:       "2026-12-05",
			expectedErr: care.ErrInvalidRepeatEnd,
		},
		{name: "the nth weekday from the 29th", spec: care.RepeatSpec{Unit: "month", Every: 1, MonthBy: "weekday"}, start: "2026-12-29", expectedErr: care.ErrInvalidRepeat},
		{
			name: "the last weekday out of the last week",
			spec: care.RepeatSpec{
				Unit:    "month",
				Every:   1,
				MonthBy: "last_weekday",
			},
			start:       "2026-12-24",
			expectedErr: care.ErrInvalidRepeat,
		},
		{name: "the last weekday in the last week", spec: care.RepeatSpec{Unit: "month", Every: 1, MonthBy: "last_weekday"}, start: "2026-12-25"},
		{name: "the fourth weekday on the 28th", spec: care.RepeatSpec{Unit: "month", Every: 1, MonthBy: "weekday"}, start: "2026-12-28"},
		{name: "an end on the start", spec: care.RepeatSpec{Unit: "day", Every: 1, EndsOn: care.DateOf(time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC))}, start: "2026-12-05"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Validate method is called,
		then it returns the expected error`, func(t *testing.T) {
			t.Parallel()

			err := repeatOf(t, &tt.spec).Validate(date(t, tt.start))

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
		})
	}
	t.Run(`Given no repetition,
	when Validate method is called,
	then it returns an invalid repetition error`, func(t *testing.T) {
		t.Parallel()
		require.ErrorIs(t, care.Repeat{}.Validate(date(t, "2026-12-05")), care.ErrInvalidRepeat)
	})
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
			name: "no product", owner: owner, plan: with(func(p *care.Plan) { p.Products = nil }),
			species: []uuid.UUID{juniper}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidProduct,
		},
		{
			name: "a repeated product", owner: owner, plan: with(func(p *care.Plan) { p.Products = append(p.Products, p.Products[0]) }),
			species: []uuid.UUID{juniper}, nextOn: "2026-12-05", expectedErr: care.ErrDuplicateProduct,
		},
		{
			name: "an unknown method", owner: owner, plan: with(func(p *care.Plan) { p.Method = "injection" }),
			species: []uuid.UUID{juniper}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidMethod,
		},
		{name: "no repetition", owner: owner, plan: validPlan(), species: []uuid.UUID{juniper}, noRepeat: true, nextOn: "2026-12-05", expectedErr: care.ErrInvalidRepeat},
		{name: "no date", owner: owner, plan: validPlan(), species: []uuid.UUID{juniper}, expectedErr: care.ErrInvalidNextOn},
		{name: "no species", owner: owner, plan: validPlan(), species: []uuid.UUID{uuid.Nil}, nextOn: "2026-12-05", expectedErr: care.ErrInvalidSpecies},
		{
			name: "a past date and two products", owner: owner,
			plan:    with(func(p *care.Plan) { p.Products = append(p.Products, fixtures.ProductDose(olive, "1 g/L")) }),
			species: []uuid.UUID{olive, juniper, olive}, nextOn: "2026-11-01",
		},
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
		spec             *care.RepeatSpec
		doneOn           string
		expectedErr      error
		expectedFinished bool
		expectedNextOn   string
	}{
		{name: "no date", schedule: fixtures.ScheduleBuilder{}, expectedErr: care.ErrInvalidAppliedOn},
		{name: "a one-off schedule", schedule: fixtures.ScheduleBuilder{}, unit: "once", doneOn: "2026-12-05", expectedFinished: true, expectedNextOn: "2026-12-05"},
		{name: "every 2 weeks done on its day", schedule: fixtures.ScheduleBuilder{}, doneOn: "2026-12-05", expectedNextOn: "2026-12-19"},
		{name: "every 2 weeks done before its day", schedule: fixtures.ScheduleBuilder{}, doneOn: "2026-12-01", expectedNextOn: "2026-12-19"},
		{name: "every 2 weeks done 3 days late", schedule: fixtures.ScheduleBuilder{}, doneOn: "2026-12-08", expectedNextOn: "2026-12-19"},
		{name: "every 2 weeks done after missing two", schedule: fixtures.ScheduleBuilder{}, doneOn: "2027-01-02", expectedNextOn: "2027-01-16"},
		{name: "a postponed schedule", schedule: fixtures.ScheduleBuilder{PostponedTo: new("2026-12-10")}, doneOn: "2026-12-10", expectedNextOn: "2026-12-19"},
		{name: "every 10 days", schedule: fixtures.ScheduleBuilder{}, spec: &care.RepeatSpec{Unit: "day", Every: 10}, doneOn: "2026-12-05", expectedNextOn: "2026-12-15"},
		{
			name: "every week on Monday and Thursday from a Saturday", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-12-05"), NextOn: new("2026-12-07")},
			spec: &care.RepeatSpec{Unit: "week", Every: 1, Weekdays: []time.Weekday{time.Thursday, time.Monday}}, doneOn: "2026-12-07", expectedNextOn: "2026-12-10",
		},
		{
			name: "every 2 weeks on Monday and Saturday", schedule: fixtures.ScheduleBuilder{},
			spec: &care.RepeatSpec{Unit: "week", Every: 2, Weekdays: []time.Weekday{time.Monday, time.Saturday}}, doneOn: "2026-12-05", expectedNextOn: "2026-12-14",
		},
		{
			name: "every month on the first Saturday", schedule: fixtures.ScheduleBuilder{},
			spec: &care.RepeatSpec{Unit: "month", Every: 1, MonthBy: "weekday"}, doneOn: "2026-12-05", expectedNextOn: "2027-01-02",
		},
		{
			name: "every month on the last Saturday", schedule: fixtures.ScheduleBuilder{NextOn: new("2026-12-26")},
			spec: &care.RepeatSpec{Unit: "month", Every: 1, MonthBy: "last_weekday"}, doneOn: "2026-12-26", expectedNextOn: "2027-01-30",
		},
		{
			name: "a daily schedule 3 times on its third time", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-12-05"), NextOn: new("2026-12-07")},
			spec: &care.RepeatSpec{Unit: "day", Every: 1, Count: 3}, doneOn: "2026-12-07", expectedFinished: true, expectedNextOn: "2026-12-07",
		},
		{
			name: "a daily schedule 3 times on its second time", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-12-05"), NextOn: new("2026-12-06")},
			spec: &care.RepeatSpec{Unit: "day", Every: 1, Count: 3}, doneOn: "2026-12-06", expectedNextOn: "2026-12-07",
		},
		{
			name: "every 2 weeks until a date before the next one", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-12-05"), NextOn: new("2026-12-19")},
			spec: &care.RepeatSpec{Unit: "week", Every: 2, EndsOn: care.DateOf(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))}, doneOn: "2026-12-19",
			expectedFinished: true, expectedNextOn: "2026-12-19",
		},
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
			if tt.spec != nil {
				tt.schedule.Repeat = new(repeatOf(t, tt.spec))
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
		require.Equal(t, s.Plan().Products, details.Products)
	})
}

func TestSchedule_ReminderSlot(t *testing.T) {
	t.Parallel()
	madrid, err := time.LoadLocation("Europe/Madrid")
	require.NoError(t, err)
	at := 9 * time.Hour
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, madrid) }
	tests := []struct {
		name         string
		nextOn       string
		postponedTo  *string
		paused       bool
		remindedAt   time.Time
		now          time.Time
		expectedDue  bool
		expectedSlot time.Time
	}{
		{name: "before the reminder time of the due day", nextOn: "2026-12-05", now: day(5, 8, 59)},
		{name: "at the reminder time of the due day", nextOn: "2026-12-05", now: day(5, 9, 0), expectedDue: true, expectedSlot: day(5, 9, 0)},
		{name: "a day after the due day without reminder", nextOn: "2026-12-05", now: day(6, 7, 0), expectedDue: true, expectedSlot: day(5, 9, 0)},
		{name: "already reminded today", nextOn: "2026-12-05", remindedAt: day(5, 9, 0), now: day(5, 20, 0)},
		{name: "reminded yesterday and still not done", nextOn: "2026-12-05", remindedAt: day(5, 9, 0), now: day(6, 9, 1)},
		{name: "reminded late the day after and still not done", nextOn: "2026-12-05", remindedAt: day(6, 7, 0), now: day(8, 9, 0)},
		{
			name: "a new occurrence after a reminded one", nextOn: "2026-12-19", remindedAt: day(5, 9, 0), now: day(19, 9, 0),
			expectedDue: true, expectedSlot: day(19, 9, 0),
		},
		{name: "postponed to tomorrow", nextOn: "2026-12-05", postponedTo: new("2026-12-06"), remindedAt: day(5, 9, 0), now: day(5, 21, 0)},
		{name: "a paused schedule", nextOn: "2026-12-05", paused: true, now: day(6, 9, 0)},
		{name: "a future date", nextOn: "2026-12-10", now: day(6, 9, 0)},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ReminderSlot method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			s := fixtures.ScheduleBuilder{NextOn: &tt.nextOn, PostponedTo: tt.postponedTo, Paused: &tt.paused}.Build()
			s.MarkReminded(tt.remindedAt)

			slot, due := s.ReminderSlot(tt.now, at)

			require.Equal(t, tt.expectedDue, due)
			require.True(t, tt.expectedSlot.Equal(slot), slot)
		})
	}
}

func TestSchedule_Skip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		schedule         fixtures.ScheduleBuilder
		spec             *care.RepeatSpec
		on               string
		expectedFinished bool
		expectedNextOn   string
	}{
		{name: "a schedule due later", on: "2026-12-01", expectedNextOn: "2026-12-19"},
		{name: "a schedule due today", on: "2026-12-05", expectedNextOn: "2026-12-19"},
		{name: "a schedule three weeks late", on: "2026-12-26", expectedNextOn: "2027-01-02"},
		{name: "a postponed schedule", schedule: fixtures.ScheduleBuilder{PostponedTo: new("2026-12-08")}, on: "2026-12-07", expectedNextOn: "2026-12-19"},
		{name: "a schedule postponed to its next date", schedule: fixtures.ScheduleBuilder{PostponedTo: new("2026-12-19")}, on: "2026-12-07", expectedNextOn: "2027-01-02"},
		{
			name: "the last of three times", schedule: fixtures.ScheduleBuilder{StartOn: new("2026-12-05"), NextOn: new("2026-12-07")},
			spec: &care.RepeatSpec{Unit: "day", Every: 1, Count: 3}, on: "2026-12-07", expectedFinished: true,
		},
		{name: "a one-off schedule", spec: &care.RepeatSpec{Unit: "once"}, on: "2026-12-01", expectedFinished: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Skip method is called,
		then it moves to the next date keeping its rhythm or it is finished`, func(t *testing.T) {
			t.Parallel()
			if tt.spec != nil {
				tt.schedule.Repeat = new(repeatOf(t, tt.spec))
			}
			s := tt.schedule.Build()

			finished, err := s.Skip(date(t, tt.on), later)

			require.NoError(t, err)
			require.Equal(t, tt.expectedFinished, finished)
			if !finished {
				require.Equal(t, tt.expectedNextOn, s.DueOn().String())
			}
		})
	}
}

func TestSchedule_ReplaceableOn(t *testing.T) {
	t.Parallel()
	soap := uuid.New()
	tests := []struct {
		name     string
		schedule fixtures.ScheduleBuilder
		product  uuid.UUID
		on       string
		expected bool
	}{
		{name: "seven days before", product: soap, on: "2026-11-28", expected: true},
		{name: "seven days after", product: soap, on: "2026-12-12", expected: true},
		{name: "eight days before", product: soap, on: "2026-11-27"},
		{name: "eight days after", product: soap, on: "2026-12-13"},
		{name: "another product", product: uuid.New(), on: "2026-12-05"},
		{name: "a paused schedule", schedule: fixtures.ScheduleBuilder{Paused: new(true)}, product: soap, on: "2026-12-05"},
	}
	for _, tt := range tests {
		t.Run(`Given an application `+tt.name+`,
		when ReplaceableOn method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			tt.schedule.ProductID = &soap
			require.Equal(t, tt.expected, tt.schedule.Build().ReplaceableOn(tt.product, date(t, tt.on)))
		})
	}
}

func TestSchedule_Postponements(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 3, 10, 0, 0, 0, time.UTC)
	fortnight := fixtures.MustRepeat("week", 2)
	tests := []struct {
		name     string
		change   func(s *care.Schedule) error
		expected int
	}{
		{name: "postponed to a later day", change: func(s *care.Schedule) error { return s.Postpone(day("2026-12-08"), now) }, expected: 3},
		{name: "postponed to the same day", change: func(s *care.Schedule) error { return s.Postpone(day("2026-12-07"), now) }, expected: 2},
		{name: "brought forward", change: func(s *care.Schedule) error { return s.Postpone(day("2026-12-05"), now) }, expected: 2},
		{name: "done", change: func(s *care.Schedule) error { _, err := s.Do(day("2026-12-07"), now); return err }},
		{name: "skipped", change: func(s *care.Schedule) error { _, err := s.Skip(day("2026-12-03"), now); return err }},
		{name: "edited with the same date", change: func(s *care.Schedule) error {
			return s.Update(new(s.Plan()), s.SpeciesIDs(), fortnight, day("2026-12-07"), now)
		}, expected: 2},
		{name: "edited with another date", change: func(s *care.Schedule) error {
			return s.Update(new(s.Plan()), s.SpeciesIDs(), fortnight, day("2026-12-20"), now)
		}},
	}
	for _, tt := range tests {
		t.Run(`Given a schedule postponed twice that is `+tt.name+`,
		when its postponements are read,
		then only a later day adds one and a new occurrence or date starts again`, func(t *testing.T) {
			t.Parallel()
			s := fixtures.ScheduleBuilder{PostponedTo: new("2026-12-07"), Postponements: new(2)}.Build()

			require.NoError(t, tt.change(s))

			require.Equal(t, tt.expected, s.Postponements())
		})
	}
}
