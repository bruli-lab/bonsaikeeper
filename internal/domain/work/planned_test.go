package work_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	pine   = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000001")
	olive  = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000002")
	maple  = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000003")
	stored = []uuid.UUID{pine, olive, maple}
)

func TestNewPlanned(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		ownerID       uuid.UUID
		treeIDs       []uuid.UUID
		details       *work.Details
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "no owner", treeIDs: []uuid.UUID{pine}, details: details(work.Transplant, "2027-03-10", ""), expectedErr: work.ErrInvalidOwner},
		{name: "no trees", ownerID: fixtures.DefaultOwnerID, details: details(work.Transplant, "2027-03-10", ""), expectedErr: work.ErrNoTrees},
		{
			name: "an empty tree", ownerID: fixtures.DefaultOwnerID, treeIDs: []uuid.UUID{pine, uuid.Nil}, details: details(work.Transplant, "2027-03-10", ""),
			expectedErr: work.ErrInvalidTree,
		},
		{
			name: "an unknown kind", ownerID: fixtures.DefaultOwnerID, treeIDs: []uuid.UUID{pine}, details: details("", "2027-03-10", ""),
			expectedErr: work.ErrInvalidKind,
		},
		{
			name: "other work without notes", ownerID: fixtures.DefaultOwnerID, treeIDs: []uuid.UUID{pine}, details: details(work.Other, "2027-03-10", ""),
			expectedErr: work.ErrMissingNotes,
		},
		{
			name: "a date in the past", ownerID: fixtures.DefaultOwnerID, treeIDs: []uuid.UUID{pine}, details: details(work.Transplant, "2026-12-01", ""),
			expectedErr: work.ErrInvalidDueOn,
		},
		{
			name: "a pruning for today", ownerID: fixtures.DefaultOwnerID, treeIDs: []uuid.UUID{pine}, details: details(work.MaintenancePruning, "2026-12-02", ""),
			expectedTrees: []uuid.UUID{pine},
		},
		{
			name: "a transplant of three trees, one twice", ownerID: fixtures.DefaultOwnerID, treeIDs: []uuid.UUID{maple, pine, olive, pine},
			details: details(work.Transplant, "2027-03-10", "Bigger pot"), expectedTrees: stored,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewPlanned function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			p, err := work.NewPlanned(fixtures.DefaultPlannedWorkID, tt.ownerID, tt.treeIDs, tt.details, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, fixtures.DefaultPlannedWorkID, p.ID())
			require.Equal(t, tt.expectedTrees, p.TreeIDs())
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
		trees       []uuid.UUID
		expectedErr error
	}{
		{
			name: "an overdue plan moved to another past date", dueOn: "2026-11-20", details: details(work.Transplant, "2026-11-21", ""), trees: stored,
			expectedErr: work.ErrInvalidDueOn,
		},
		{name: "other work without notes", dueOn: "2027-03-10", details: details(work.Other, "2027-03-10", ""), trees: stored, expectedErr: work.ErrMissingNotes},
		{name: "no trees left", dueOn: "2027-03-10", details: details(work.Transplant, "2027-03-10", ""), expectedErr: work.ErrNoTrees},
		{name: "an overdue plan keeping its date", dueOn: "2026-11-20", details: details(work.WiringOff, "2026-11-20", "Check the wire"), trees: stored},
		{name: "a plan moved to April without the maple", dueOn: "2027-03-10", details: details(work.Transplant, "2027-04-01", ""), trees: []uuid.UUID{olive, pine}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Update method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: &tt.dueOn, TreeIDs: &stored}.Build()
			previous := p.Details()

			err := p.Update(tt.details, tt.trees, today, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, previous, p.Details())
				require.Equal(t, stored, p.TreeIDs())
				return
			}
			require.NoError(t, err)
			require.Equal(t, *tt.details, p.Details())
			require.Len(t, p.TreeIDs(), len(tt.trees))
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
		name          string
		doneOn        string
		trees         []uuid.UUID
		caseID        uuid.UUID
		expectedErr   error
		expectedDone  []uuid.UUID
		expectedLeft  []uuid.UUID
		expectedEnded bool
	}{
		{name: "a date in the future", doneOn: "2026-12-05", expectedErr: work.ErrInvalidDoneOn},
		{name: "a tree outside the plan", doneOn: "2026-12-02", trees: []uuid.UUID{uuid.New()}, expectedErr: work.ErrTreeNotPlanned},
		{name: "no tree ticked", doneOn: "2026-12-02", trees: []uuid.UUID{}, expectedErr: work.ErrNoTrees},
		{name: "every tree", doneOn: "2026-12-02", expectedDone: stored, expectedLeft: []uuid.UUID{}, expectedEnded: true},
		{name: "only the pine", doneOn: "2026-12-02", trees: []uuid.UUID{pine}, expectedDone: []uuid.UUID{pine}, expectedLeft: []uuid.UUID{olive, maple}},
		{
			name: "the pine and the olive of a health case", doneOn: "2026-12-01", trees: []uuid.UUID{olive, pine}, caseID: uuid.New(),
			expectedDone: []uuid.UUID{pine, olive}, expectedLeft: []uuid.UUID{maple},
		},
	}
	for _, tt := range tests {
		t.Run(`Given a planned transplant of three trees and `+tt.name+`,
		when Do method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: new("2026-11-28"), Notes: new("Bigger pot"), CaseID: &tt.caseID, TreeIDs: &stored}.Build()

			works, err := p.Do(tt.trees, uuid.New, date(t, tt.doneOn), today, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, stored, p.TreeIDs())
				return
			}
			require.NoError(t, err)
			done := make([]uuid.UUID, 0, len(works))
			for _, w := range works {
				done = append(done, w.TreeID())
				require.Equal(t, p.OwnerID(), w.OwnerID())
				require.Equal(t, work.Transplant, w.Details().Kind)
				require.Equal(t, "Bigger pot", w.Details().Notes.String())
				require.Equal(t, tt.doneOn, w.Details().On.String())
				require.Equal(t, tt.caseID, w.CaseID())
			}
			require.Equal(t, tt.expectedDone, done)
			require.Equal(t, tt.expectedLeft, p.TreeIDs())
			require.Equal(t, tt.expectedEnded, p.Finished())
		})
	}
}

func TestPlanned_ReminderSlot(t *testing.T) {
	t.Parallel()
	madrid, err := time.LoadLocation("Europe/Madrid")
	require.NoError(t, err)
	at := 9 * time.Hour
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, madrid) }
	tests := []struct {
		name             string
		dueOn            string
		remindedAt       time.Time
		now              time.Time
		expectedDue      bool
		expectedRepeated bool
		expectedSlot     time.Time
	}{
		{name: "before the reminder time of the due day", dueOn: "2026-12-05", now: day(5, 8, 59)},
		{name: "at the reminder time of the due day", dueOn: "2026-12-05", now: day(5, 9, 0), expectedDue: true, expectedSlot: day(5, 9, 0)},
		{name: "already reminded today", dueOn: "2026-12-05", remindedAt: day(5, 9, 0), now: day(5, 20, 0)},
		{
			name: "reminded yesterday and still not done", dueOn: "2026-12-05", remindedAt: day(5, 9, 0), now: day(6, 9, 1),
			expectedDue: true, expectedRepeated: true, expectedSlot: day(6, 9, 0),
		},
		{
			name: "postponed after a reminder", dueOn: "2026-12-06", remindedAt: day(5, 9, 0), now: day(6, 9, 0),
			expectedDue: true, expectedSlot: day(6, 9, 0),
		},
		{name: "a future date", dueOn: "2026-12-10", now: day(6, 9, 0)},
	}
	for _, tt := range tests {
		t.Run(`Given a planned work and `+tt.name+`,
		when ReminderSlot method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: &tt.dueOn}.Build()
			p.MarkReminded(tt.remindedAt)

			slot, repeated, due := p.ReminderSlot(tt.now, at)

			require.Equal(t, tt.expectedDue, due)
			require.Equal(t, tt.expectedRepeated, repeated)
			require.True(t, tt.expectedSlot.Equal(slot), slot)
			require.True(t, tt.remindedAt.Equal(p.RemindedAt()))
		})
	}
}
