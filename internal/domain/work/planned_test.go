package work_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNewPlanned(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		ownerID     uuid.UUID
		treeID      uuid.UUID
		details     *work.Details
		expectedErr error
	}{
		{name: "no owner", treeID: fixtures.DefaultTreeID, details: details(work.Transplant, "2027-03-10", ""), expectedErr: work.ErrInvalidOwner},
		{name: "no tree", ownerID: fixtures.DefaultOwnerID, details: details(work.Transplant, "2027-03-10", ""), expectedErr: work.ErrInvalidTree},
		{
			name: "an unknown kind", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details("", "2027-03-10", ""),
			expectedErr: work.ErrInvalidKind,
		},
		{
			name: "other work without notes", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.Other, "2027-03-10", ""),
			expectedErr: work.ErrMissingNotes,
		},
		{
			name: "a date in the past", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.Transplant, "2026-12-01", ""),
			expectedErr: work.ErrInvalidDueOn,
		},
		{name: "a pruning for today", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.MaintenancePruning, "2026-12-02", "")},
		{name: "a transplant in March", ownerID: fixtures.DefaultOwnerID, treeID: fixtures.DefaultTreeID, details: details(work.Transplant, "2027-03-10", "Bigger pot")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewPlanned function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			p, err := work.NewPlanned(fixtures.DefaultPlannedWorkID, tt.ownerID, tt.treeID, tt.details, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, fixtures.DefaultPlannedWorkID, p.ID())
			require.Equal(t, tt.treeID, p.TreeID())
			require.True(t, p.OwnedBy(tt.ownerID))
			require.Equal(t, tt.details.On, p.DueOn())
			require.Equal(t, *tt.details, p.Details())
		})
	}
}

func TestPlanned_Update(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		dueOn       string
		details     *work.Details
		expectedErr error
	}{
		{name: "an overdue plan moved to another past date", dueOn: "2026-11-20", details: details(work.Transplant, "2026-11-21", ""), expectedErr: work.ErrInvalidDueOn},
		{name: "other work without notes", dueOn: "2027-03-10", details: details(work.Other, "2027-03-10", ""), expectedErr: work.ErrMissingNotes},
		{name: "an overdue plan keeping its date", dueOn: "2026-11-20", details: details(work.WiringOff, "2026-11-20", "Check the wire")},
		{name: "a plan moved to April", dueOn: "2027-03-10", details: details(work.Transplant, "2027-04-01", "")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Update method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: &tt.dueOn}.Build()
			previous := p.Details()

			err := p.Update(tt.details, today, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, previous, p.Details())
				return
			}
			require.NoError(t, err)
			require.Equal(t, *tt.details, p.Details())
			require.Equal(t, later, p.UpdatedAt())
		})
	}
}

func TestPlanned_Postpone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		to          string
		expectedErr error
	}{
		{name: "yesterday", to: "2026-12-01", expectedErr: work.ErrInvalidDueOn},
		{name: "tomorrow", to: "2026-12-03"},
	}
	for _, tt := range tests {
		t.Run(`Given an overdue planned work and `+tt.name+`,
		when Postpone method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: new("2026-11-28")}.Build()

			err := p.Postpone(date(t, tt.to), today, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, "2026-11-28", p.DueOn().String())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.to, p.DueOn().String())
		})
	}
}

func TestPlanned_Do(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		doneOn      string
		caseID      uuid.UUID
		expectedErr error
	}{
		{name: "a date in the future", doneOn: "2026-12-05", expectedErr: work.ErrInvalidDoneOn},
		{name: "today", doneOn: "2026-12-02"},
		{name: "today and a health case", doneOn: "2026-12-02", caseID: uuid.New()},
	}
	for _, tt := range tests {
		t.Run(`Given a planned transplant and `+tt.name+`,
		when Do method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: new("2026-11-28"), Notes: new("Bigger pot"), CaseID: &tt.caseID}.Build()
			workID := uuid.New()

			w, err := p.Do(workID, date(t, tt.doneOn), today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, workID, w.ID())
			require.Equal(t, p.TreeID(), w.TreeID())
			require.Equal(t, p.OwnerID(), w.OwnerID())
			require.Equal(t, work.Transplant, w.Details().Kind)
			require.Equal(t, "Bigger pot", w.Details().Notes.String())
			require.Equal(t, tt.doneOn, w.Details().On.String())
			require.Equal(t, tt.caseID, w.CaseID())
		})
	}
}
