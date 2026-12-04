package work_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	now   = time.Date(2026, time.December, 2, 18, 0, 0, 0, time.UTC)
	later = now.Add(time.Hour)
	today = care.DateOf(now)
)

func date(t *testing.T, value string) care.Date {
	t.Helper()
	d, err := care.ParseDate(value)
	require.NoError(t, err)
	return d
}

func details(kind work.Kind, on, notes string) *work.Details {
	d := fixtures.WorkDetailsBuilder{Kind: &kind, On: &on, Notes: &notes}.Build()
	return &d
}

func TestParseKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expected    work.Kind
		expectedErr error
	}{
		{name: "a transplant", value: "transplant", expected: work.Transplant},
		{name: "candle removal", value: "candle_removal", expected: work.CandleRemoval},
		{name: "an inspection, now a reminder", value: "inspection", expectedErr: work.ErrInvalidKind},
		{name: "a layering", value: "layering", expected: work.Layering},
		{name: "an empty value", value: "", expectedErr: work.ErrInvalidKind},
		{name: "an unknown kind", value: "watering", expectedErr: work.ErrInvalidKind},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseKind function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			k, err := work.ParseKind(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, k)
		})
	}
}

func TestParseNotes(t *testing.T) {
	t.Parallel()
	t.Run(`Given notes with a control character,
	when ParseNotes function is called,
	then it returns an invalid notes error`, func(t *testing.T) {
		t.Parallel()

		_, err := work.ParseNotes("a\x00b")

		require.ErrorIs(t, err, work.ErrInvalidNotes)
	})
}

func TestNewWork(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		ownerID     uuid.UUID
		treeID      uuid.UUID
		details     *work.Details
		expectedErr error
	}{
		{name: "no owner", treeID: fixtures.DefaultTreeID, details: details(work.Transplant, "2026-12-01", ""), expectedErr: work.ErrInvalidOwner},
		{name: "no tree", ownerID: fixtures.DefaultOwnerID, details: details(work.Transplant, "2026-12-01", ""), expectedErr: work.ErrInvalidTree},
		{
			name: "an unknown kind", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details("watering", "2026-12-01", ""),
			expectedErr: work.ErrInvalidKind,
		},
		{
			name: "a date in the future", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.Transplant, "2026-12-03", ""),
			expectedErr: work.ErrInvalidDoneOn,
		},
		{
			name: "other work without notes", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.Other, "2026-12-01", ""),
			expectedErr: work.ErrMissingNotes,
		},
		{name: "a pruning done today", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.StructuralPruning, "2026-12-02", "")},
		{name: "other work with notes", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.Other, "2026-11-20", "Moss cleaned")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewWork function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			w, err := work.NewWork(fixtures.DefaultWorkID, tt.ownerID, tt.treeID, tt.details, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, fixtures.DefaultWorkID, w.ID())
			require.Equal(t, tt.treeID, w.TreeID())
			require.True(t, w.OwnedBy(tt.ownerID))
			require.Equal(t, *tt.details, w.Details())
			require.Equal(t, now, w.CreatedAt())
		})
	}
}

func TestWork_Update(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		details     *work.Details
		expectedErr error
	}{
		{name: "a date in the future", details: details(work.Transplant, "2026-12-10", ""), expectedErr: work.ErrInvalidDoneOn},
		{name: "a defoliation", details: details(work.Defoliation, "2026-06-01", "Half of the leaves")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Update method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			w := fixtures.WorkBuilder{}.Build()
			previous := w.Details()

			err := w.Update(tt.details, today, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, previous, w.Details())
				return
			}
			require.NoError(t, err)
			require.Equal(t, *tt.details, w.Details())
			require.Equal(t, later, w.UpdatedAt())
		})
	}
}
