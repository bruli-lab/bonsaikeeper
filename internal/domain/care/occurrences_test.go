package care_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/stretchr/testify/require"
)

func TestSchedule_Occurrences(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		schedule fixtures.ScheduleBuilder
		until    string
		limit    int
		expected []string
	}{
		{
			name: "a schedule every 2 weeks", schedule: fixtures.ScheduleBuilder{}, until: "2027-01-31", limit: 10,
			expected: []string{"2026-12-05", "2026-12-19", "2027-01-02", "2027-01-16", "2027-01-30"},
		},
		{
			name: "a schedule every 2 weeks with a lower limit", schedule: fixtures.ScheduleBuilder{}, until: "2027-01-31", limit: 2,
			expected: []string{"2026-12-05", "2026-12-19"},
		},
		{
			name: "a one-off schedule", schedule: fixtures.ScheduleBuilder{Repeat: new(fixtures.MustRepeat("once", 0))}, until: "2027-12-31", limit: 10,
			expected: []string{"2026-12-05"},
		},
		{name: "a paused schedule", schedule: fixtures.ScheduleBuilder{Paused: new(true)}, until: "2027-12-31", limit: 10},
		{name: "a schedule due after the end", schedule: fixtures.ScheduleBuilder{}, until: "2026-12-04", limit: 10},
		{name: "no limit", schedule: fixtures.ScheduleBuilder{}, until: "2027-12-31"},
		{
			name: "a postponed schedule", schedule: fixtures.ScheduleBuilder{PostponedTo: new("2026-12-10")}, until: "2027-01-05", limit: 10,
			expected: []string{"2026-12-10", "2026-12-19", "2027-01-02"},
		},
		{
			name: "a schedule postponed past its next date", schedule: fixtures.ScheduleBuilder{PostponedTo: new("2026-12-22")}, until: "2027-01-05", limit: 10,
			expected: []string{"2026-12-22", "2027-01-02"},
		},
		{
			name: "a season every 4 weeks from the 11th of September to the 6th of November",
			schedule: fixtures.ScheduleBuilder{
				StartOn: new("2027-09-11"), NextOn: new("2027-09-11"), Repeat: new(fixtures.MustSeasonRepeat("week", 4, "11-06")),
			},
			until: "2028-10-31", limit: 10,
			expected: []string{"2027-09-11", "2027-10-09", "2027-11-06", "2028-09-11", "2028-10-09"},
		},
		{
			name: "a daily schedule 3 times", schedule: fixtures.ScheduleBuilder{
				StartOn: new("2026-12-05"), NextOn: new("2026-12-05"), Repeat: new(must(care.NewRepeat(&care.RepeatSpec{Unit: "day", Every: 1, Count: 3}))),
			},
			until: "2027-12-31", limit: 10,
			expected: []string{"2026-12-05", "2026-12-06", "2026-12-07"},
		},
		{
			name: "every week until a date", schedule: fixtures.ScheduleBuilder{
				Repeat: new(must(care.NewRepeat(&care.RepeatSpec{Unit: "week", Every: 1, EndsOn: care.DateOf(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))}))),
			},
			until: "2027-12-31", limit: 10,
			expected: []string{"2026-12-05", "2026-12-12", "2026-12-19"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Occurrences method is called,
		then it returns the dates it falls on up to the end`, func(t *testing.T) {
			t.Parallel()
			s := tt.schedule.Build()

			dates := s.Occurrences(date(t, tt.until), tt.limit)

			got := make([]string, 0, len(dates))
			for _, d := range dates {
				got = append(got, d.String())
			}
			require.Len(t, got, len(tt.expected))
			if len(tt.expected) > 0 {
				require.Equal(t, tt.expected, got)
			}
		})
	}
}
