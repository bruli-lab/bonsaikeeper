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

func TestPlanned_DoYearly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		yearly, dueOn   string
		alreadyDone     []uuid.UUID
		doneOn          string
		trees           []uuid.UUID
		expectedErr     error
		expectedWorks   []uuid.UUID
		expectedDone    []uuid.UUID
		expectedPending []uuid.UUID
		expectedDueOn   string
		expectedYearly  string
	}{
		{
			name: "only the pine of a postponed plan", yearly: "2026-11-15", dueOn: "2026-11-28", doneOn: "2026-12-01", trees: []uuid.UUID{pine},
			expectedWorks: []uuid.UUID{pine}, expectedDone: []uuid.UUID{pine}, expectedPending: []uuid.UUID{olive, maple},
			expectedDueOn: "2026-11-28", expectedYearly: "2026-11-15",
		},
		{
			name: "the olive again", yearly: "2026-11-15", dueOn: "2026-11-15", alreadyDone: []uuid.UUID{olive}, doneOn: "2026-12-01",
			trees: []uuid.UUID{olive}, expectedErr: work.ErrTreeNotPlanned,
		},
		{
			name: "the last trees of a postponed plan", yearly: "2026-11-15", dueOn: "2026-11-28", alreadyDone: []uuid.UUID{olive}, doneOn: "2026-12-01",
			trees: []uuid.UUID{maple, pine}, expectedWorks: []uuid.UUID{pine, maple}, expectedPending: stored,
			expectedDueOn: "2027-11-15", expectedYearly: "2027-11-15",
		},
		{
			name: "every pending tree by default", yearly: "2026-11-15", dueOn: "2026-11-15", alreadyDone: []uuid.UUID{olive}, doneOn: "2026-12-01",
			expectedWorks: []uuid.UUID{pine, maple}, expectedPending: stored, expectedDueOn: "2027-11-15", expectedYearly: "2027-11-15",
		},
		{
			name: "a plan a year late", yearly: "2025-11-15", dueOn: "2025-11-15", doneOn: "2026-12-01",
			expectedWorks: stored, expectedPending: stored, expectedDueOn: "2027-11-15", expectedYearly: "2027-11-15",
		},
	}
	for _, tt := range tests {
		t.Run(`Given a yearly plan of three trees and `+tt.name+`,
		when Do method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{DueOn: &tt.dueOn, Yearly: &tt.yearly, DoneTrees: &tt.alreadyDone, TreeIDs: &stored}.Build()

			works, err := p.Do(tt.trees, uuid.New, date(t, tt.doneOn), today, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			done := make([]uuid.UUID, 0, len(works))
			for _, w := range works {
				done = append(done, w.TreeID())
				require.Equal(t, tt.doneOn, w.Details().On.String())
			}
			require.Equal(t, tt.expectedWorks, done)
			require.Equal(t, stored, p.TreeIDs())
			require.Equal(t, tt.expectedDone, p.DoneTreeIDs())
			require.Equal(t, tt.expectedPending, p.PendingTreeIDs())
			require.Equal(t, tt.expectedDueOn, p.DueOn().String())
			require.Equal(t, tt.expectedYearly, p.Yearly().String())
			require.False(t, p.Finished())
		})
	}
}

func TestPlanned_SetYearly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		yearly         *string
		set            bool
		expectedYearly string
		expectedTrees  []uuid.UUID
		expectedDone   []uuid.UUID
	}{
		{name: "a one-off plan made yearly", set: true, expectedYearly: "2027-03-10", expectedTrees: stored},
		{name: "a yearly plan kept yearly", yearly: new("2026-11-15"), set: true, expectedYearly: "2026-11-15", expectedTrees: stored, expectedDone: []uuid.UUID{olive}},
		{name: "a yearly plan made one-off", yearly: new("2026-11-15"), expectedTrees: []uuid.UUID{pine, maple}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when SetYearly method is called,
		then the plan keeps the expected trees`, func(t *testing.T) {
			t.Parallel()
			var done []uuid.UUID
			if tt.yearly != nil {
				done = []uuid.UUID{olive}
			}
			p := fixtures.PlannedWorkBuilder{Yearly: tt.yearly, DoneTrees: &done, TreeIDs: &stored}.Build()

			p.SetYearly(tt.set)

			require.Equal(t, tt.set, p.IsYearly())
			require.Equal(t, tt.expectedYearly, p.Yearly().String())
			require.Equal(t, tt.expectedTrees, p.TreeIDs())
			require.Equal(t, tt.expectedDone, p.DoneTreeIDs())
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
		name         string
		dueOn        string
		remindedAt   time.Time
		now          time.Time
		expectedDue  bool
		expectedSlot time.Time
	}{
		{name: "before the reminder time of the due day", dueOn: "2026-12-05", now: day(5, 8, 59)},
		{name: "at the reminder time of the due day", dueOn: "2026-12-05", now: day(5, 9, 0), expectedDue: true, expectedSlot: day(5, 9, 0)},
		{name: "already reminded today", dueOn: "2026-12-05", remindedAt: day(5, 9, 0), now: day(5, 20, 0)},
		{name: "reminded yesterday and still not done", dueOn: "2026-12-05", remindedAt: day(5, 9, 0), now: day(6, 9, 1)},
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

			slot, due := p.ReminderSlot(tt.now, at)

			require.Equal(t, tt.expectedDue, due)
			require.True(t, tt.expectedSlot.Equal(slot), slot)
			require.True(t, tt.remindedAt.Equal(p.RemindedAt()))
		})
	}
}

func TestPlanned_Postponements(t *testing.T) {
	t.Parallel()
	pine, olive := uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a"), uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4b")
	first := date(t, "2026-12-01")
	both := []uuid.UUID{pine, olive}
	do := func(trees []uuid.UUID) func(p *work.Planned) error {
		return func(p *work.Planned) error {
			_, err := p.Do(trees, uuid.New, first, first, later)
			return err
		}
	}
	update := func(on care.Date) func(p *work.Planned) error {
		return func(p *work.Planned) error {
			details := p.Details()
			details.On = on
			return p.Update(&details, both, first, later)
		}
	}
	postpone := func(to care.Date) func(p *work.Planned) error {
		return func(p *work.Planned) error {
			return p.Postpone(to, first, later)
		}
	}
	tests := []struct {
		name     string
		change   func(p *work.Planned) error
		expected int
	}{
		{name: "postponed to a later day", change: postpone(date(t, "2026-12-08")), expected: 3},
		{name: "postponed to the same day", change: postpone(date(t, "2026-12-07")), expected: 2},
		{name: "done for one tree", change: do([]uuid.UUID{pine}), expected: 2},
		{name: "done for every tree of the year", change: do(nil)},
		{name: "edited with the same date", change: update(date(t, "2026-12-07")), expected: 2},
		{name: "edited with another date", change: update(date(t, "2026-12-20"))},
	}
	for _, tt := range tests {
		t.Run(`Given a yearly planned work postponed twice that is `+tt.name+`,
		when its postponements are read,
		then only a later day adds one and a new year or date starts again`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.PlannedWorkBuilder{TreeIDs: &both, Yearly: new("2026-12-01"), DueOn: new("2026-12-07"), Postponements: new(2)}.Build()

			require.NoError(t, tt.change(p))

			require.Equal(t, tt.expected, p.Postponements())
		})
	}
}
