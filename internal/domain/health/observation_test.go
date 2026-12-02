package health_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNewObservation(t *testing.T) {
	t.Parallel()
	notes := must(health.ParseText("New shoots look healthy.", health.MaxNotesLength, health.ErrInvalidNotes))
	tests := []struct {
		name        string
		c           *health.Case
		on          string
		trend       health.Trend
		notes       health.Text
		expectedErr error
	}{
		{name: "a closed case", c: fixtures.CaseBuilder{ClosedOn: new("2026-12-01")}.Build(), on: "2026-12-02", trend: health.Better, expectedErr: health.ErrCaseClosed},
		{name: "no trend nor notes", c: fixtures.CaseBuilder{}.Build(), on: "2026-12-02", expectedErr: health.ErrEmptyObservation},
		{name: "an unknown trend", c: fixtures.CaseBuilder{}.Build(), on: "2026-12-02", trend: "fine", expectedErr: health.ErrInvalidTrend},
		{name: "a date before it was noticed", c: fixtures.CaseBuilder{}.Build(), on: "2026-11-27", trend: health.Same, expectedErr: health.ErrInvalidObservedOn},
		{name: "a date in the future", c: fixtures.CaseBuilder{}.Build(), on: "2026-12-04", trend: health.Same, expectedErr: health.ErrInvalidObservedOn},
		{name: "only notes", c: fixtures.CaseBuilder{}.Build(), on: "2026-11-28", notes: notes},
		{name: "a trend and notes", c: fixtures.CaseBuilder{}.Build(), on: "2026-12-03", trend: health.Better, notes: notes},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewObservation function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()

			o, err := health.NewObservation(id, tt.c, date(tt.on), tt.trend, tt.notes, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, id, o.ID())
			require.Equal(t, tt.c.ID(), o.CaseID())
			require.False(t, o.IsDiagnosis())
			require.Equal(t, health.ObservationData{ID: id, CaseID: tt.c.ID(), On: date(tt.on), Trend: tt.trend, Notes: tt.notes, CreatedAt: now}, o.Data())
		})
	}
}

func TestNewDiagnosisObservation(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case,
	when NewDiagnosisObservation function is called,
	then it keeps the current diagnosis of the case`, func(t *testing.T) {
		t.Parallel()
		c := fixtures.CaseBuilder{}.Build()

		o, err := health.NewDiagnosisObservation(uuid.New(), c, date("2026-12-02"), today, now)

		require.NoError(t, err)
		require.True(t, o.IsDiagnosis())
		require.Equal(t, c.Diagnosis(), o.Data().Diagnosis)
	})
}
