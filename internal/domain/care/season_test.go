package care_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/stretchr/testify/require"
)

func seasonEnd(t *testing.T, value string) care.MonthDay {
	t.Helper()
	md, err := care.ParseMonthDay(value)
	require.NoError(t, err)
	return md
}

func TestParseMonthDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expected    string
		expectedErr error
	}{
		{name: "a valid month and day", value: "06-19", expected: "06-19"},
		{name: "the 29th of February", value: "02-29", expected: "02-29"},
		{name: "an empty value", value: "", expectedErr: care.ErrInvalidRepeatEnd},
		{name: "a day out of the month", value: "04-31", expectedErr: care.ErrInvalidRepeatEnd},
		{name: "an unknown month", value: "13-01", expectedErr: care.ErrInvalidRepeatEnd},
		{name: "a full date", value: "2027-06-19", expectedErr: care.ErrInvalidRepeatEnd},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseMonthDay function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			md, err := care.ParseMonthDay(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, md.String())
		})
	}
}

func TestNewRepeat_Season(t *testing.T) {
	t.Parallel()
	end := care.MonthDayOf(care.DateOf(time.Date(2027, time.June, 19, 0, 0, 0, 0, time.UTC)))
	tests := []struct {
		name        string
		spec        care.RepeatSpec
		expectedErr error
	}{
		{name: "a season every 4 weeks", spec: care.RepeatSpec{Unit: "week", Every: 4, SeasonEnd: end}},
		{name: "a season every 10 days", spec: care.RepeatSpec{Unit: "day", Every: 10, SeasonEnd: end}},
		{name: "a season every month", spec: care.RepeatSpec{Unit: "month", Every: 1, SeasonEnd: end}},
		{name: "a season every year", spec: care.RepeatSpec{Unit: "year", Every: 1, SeasonEnd: end}, expectedErr: care.ErrInvalidRepeatEnd},
		{
			name: "a season with weekdays", spec: care.RepeatSpec{Unit: "week", Every: 1, Weekdays: []time.Weekday{time.Saturday}, SeasonEnd: end},
			expectedErr: care.ErrInvalidRepeatEnd,
		},
		{name: "a season with a count", spec: care.RepeatSpec{Unit: "week", Every: 1, Count: 3, SeasonEnd: end}, expectedErr: care.ErrInvalidRepeatEnd},
		{
			name: "a season with an end date", spec: care.RepeatSpec{Unit: "week", Every: 1, EndsOn: care.DateOf(later), SeasonEnd: end},
			expectedErr: care.ErrInvalidRepeatEnd,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewRepeat function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			r, err := care.NewRepeat(&tt.spec)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.True(t, r.IsSeasonal())
			require.Equal(t, "06-19", r.SeasonEnd().String())
			require.Empty(t, r.Weekdays(care.DateOf(later)))
		})
	}
}

func TestSchedule_DoSeason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		unit     string
		every    int
		end      string
		start    string
		doneOn   []string
		expected []string
	}{
		{
			name: "Sulfatodyo every 4 weeks from the 24th of April to the 19th of June", unit: "week", every: 4, end: "06-19", start: "2027-04-24",
			expected: []string{"2027-05-22", "2027-06-19", "2028-04-24", "2028-05-22", "2028-06-19", "2029-04-24"},
		},
		{
			name: "the summer every 2 weeks from the 3rd of July to the 28th of August", unit: "week", every: 2, end: "08-28", start: "2027-07-03",
			expected: []string{"2027-07-17", "2027-07-31", "2027-08-14", "2027-08-28", "2028-07-03", "2028-07-17"},
		},
		{
			name: "a season over the new year every month", unit: "month", every: 1, end: "02-28", start: "2026-11-15",
			expected: []string{"2026-12-15", "2027-01-15", "2027-02-15", "2027-11-15", "2027-12-15"},
		},
		{
			name: "a season of one day", unit: "day", every: 7, end: "04-24", start: "2027-04-24",
			expected: []string{"2028-04-24", "2029-04-24"},
		},
		{
			name: "a season done after it closed", unit: "week", every: 4, end: "06-19", start: "2027-04-24",
			doneOn: []string{"2027-07-10"}, expected: []string{"2028-04-24"},
		},
		{
			name: "a season done a few days late", unit: "week", every: 4, end: "06-19", start: "2027-04-24",
			doneOn: []string{"2027-04-27"}, expected: []string{"2027-05-22"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Do method is called again and again,
		then it walks the season and starts it again the next year`, func(t *testing.T) {
			t.Parallel()
			rep := repeatOf(t, &care.RepeatSpec{Unit: tt.unit, Every: tt.every, SeasonEnd: seasonEnd(t, tt.end)})
			s := fixtures.ScheduleBuilder{Repeat: &rep, StartOn: &tt.start, NextOn: &tt.start}.Build()
			got := make([]string, 0, len(tt.expected))

			for i := range tt.expected {
				doneOn := s.NextOn()
				if i < len(tt.doneOn) {
					doneOn = date(t, tt.doneOn[i])
				}
				finished, err := s.Do(doneOn, later)
				require.NoError(t, err)
				require.False(t, finished)
				got = append(got, s.NextOn().String())
			}

			require.Equal(t, tt.expected, got)
		})
	}
}

func TestRepeat_SeasonEndAfter(t *testing.T) {
	t.Parallel()
	t.Run(`Given a season that ends on the 19th of June,
	when SeasonEndAfter method is called,
	then it returns the end of the season of that date`, func(t *testing.T) {
		t.Parallel()
		rep := repeatOf(t, &care.RepeatSpec{Unit: "week", Every: 4, SeasonEnd: seasonEnd(t, "06-19")})

		require.Equal(t, "2027-06-19", rep.SeasonEndAfter(date(t, "2027-04-24")).String())
		require.Equal(t, "2027-06-19", rep.SeasonEndAfter(date(t, "2027-06-19")).String())
		require.Equal(t, "2028-06-19", rep.SeasonEndAfter(date(t, "2028-04-24")).String())
		require.True(t, rep.SeasonEndAfter(care.Date{}).IsZero())
		require.True(t, repeat(t, "week", 2).SeasonEndAfter(date(t, "2027-04-24")).IsZero())
	})
}
