package memo_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	pine  = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000001")
	olive = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000002")
	today = date("2026-12-04")
	now   = time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC)
	once  = fixtures.MustRepeat("once", 0)
	month = fixtures.MustRepeat("month", 1)
)

func date(value string) care.Date {
	d, err := care.ParseDate(value)
	if err != nil {
		panic(err)
	}
	return d
}

func details(title string) *memo.Details {
	d := fixtures.MemoDetailsBuilder{Title: &title}.Build()
	return &d
}

func TestParseTitle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expected    string
		expectedErr error
	}{
		{name: "an empty title", value: "  ", expectedErr: memo.ErrInvalidTitle},
		{name: "a title too long", value: strings.Repeat("a", memo.MaxTitleLength+1), expectedErr: memo.ErrInvalidTitle},
		{name: "a title with a control character", value: "Buy\x07akadama", expectedErr: memo.ErrInvalidTitle},
		{name: "a title on two lines", value: "Buy\nakadama", expected: "Buy akadama"},
		{name: "a title with extra spaces", value: "  Look   at the olive ", expected: "Look at the olive"},
		{name: "a title of the maximum length", value: strings.Repeat("à", memo.MaxTitleLength), expected: strings.Repeat("à", memo.MaxTitleLength)},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseTitle function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			title, err := memo.ParseTitle(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, title.String())
		})
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		ownerID       uuid.UUID
		details       *memo.Details
		treeIDs       []uuid.UUID
		on            care.Date
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "no owner", details: details("Buy akadama"), on: today, expectedErr: memo.ErrInvalidOwner},
		{name: "no title", ownerID: fixtures.DefaultOwnerID, details: &memo.Details{}, on: today, expectedErr: memo.ErrInvalidTitle},
		{name: "a date in the past", ownerID: fixtures.DefaultOwnerID, details: details("Buy akadama"), on: date("2026-12-03"), expectedErr: memo.ErrInvalidDueOn},
		{name: "an empty tree", ownerID: fixtures.DefaultOwnerID, details: details("Look"), treeIDs: []uuid.UUID{uuid.Nil}, on: today, expectedErr: memo.ErrInvalidTree},
		{name: "a reminder without trees for today", ownerID: fixtures.DefaultOwnerID, details: details("Buy akadama"), on: today},
		{
			name: "a reminder for two trees, one twice", ownerID: fixtures.DefaultOwnerID, details: details("Look at the roots"),
			treeIDs: []uuid.UUID{olive, pine, olive}, on: date("2027-01-04"), expectedTrees: []uuid.UUID{pine, olive},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when New function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			m, err := memo.New(fixtures.DefaultMemoID, tt.ownerID, tt.details, tt.treeIDs, once, tt.on, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, fixtures.DefaultMemoID, m.ID())
			require.True(t, m.OwnedBy(tt.ownerID))
			require.Equal(t, *tt.details, m.Details())
			require.Equal(t, tt.expectedTrees, m.TreeIDs())
			require.Equal(t, tt.on, m.DueOn())
			require.Equal(t, now, m.CreatedAt())
		})
	}
}

func TestMemo_Update(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		memo              *memo.Memo
		repeat            care.Repeat
		on                care.Date
		expectedErr       error
		expectedStart     care.Date
		expectedNext      care.Date
		expectedPostponed care.Date
	}{
		{
			name: "a new date in the past", memo: fixtures.MemoBuilder{}.Build(), repeat: once, on: date("2026-12-01"),
			expectedErr: memo.ErrInvalidDueOn,
		},
		{
			name: "an overdue reminder whose date is kept", memo: fixtures.MemoBuilder{StartOn: new("2026-11-20")}.Build(), repeat: once,
			on: date("2026-11-20"), expectedStart: date("2026-11-20"), expectedNext: date("2026-11-20"),
		},
		{
			name: "a postponed monthly reminder with the same repetition and date", repeat: month, on: date("2027-02-12"),
			memo:          fixtures.MemoBuilder{Repeat: &month, StartOn: new("2027-01-10"), NextOn: new("2027-02-10"), PostponedTo: new("2027-02-12")}.Build(),
			expectedStart: date("2027-01-10"), expectedNext: date("2027-02-10"), expectedPostponed: date("2027-02-12"),
		},
		{
			name: "a monthly reminder moved to another date", repeat: month, on: date("2027-03-01"),
			memo:          fixtures.MemoBuilder{Repeat: &month, StartOn: new("2027-01-10"), NextOn: new("2027-02-10")}.Build(),
			expectedStart: date("2027-03-01"), expectedNext: date("2027-03-01"),
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Update method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			err := tt.memo.Update(details("Look at the roots again"), []uuid.UUID{pine}, tt.repeat, tt.on, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, "Look at the roots", tt.memo.Details().Title.String())
				return
			}
			require.NoError(t, err)
			require.Equal(t, "Look at the roots again", tt.memo.Details().Title.String())
			require.Equal(t, []uuid.UUID{pine}, tt.memo.TreeIDs())
			require.Equal(t, tt.expectedStart, tt.memo.StartOn())
			require.Equal(t, tt.expectedNext, tt.memo.NextOn())
			require.Equal(t, tt.expectedPostponed, tt.memo.PostponedTo())
		})
	}
}

func TestMemo_Postpone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		to                care.Date
		expectedErr       error
		expectedDue       care.Date
		expectedPostponed care.Date
	}{
		{name: "a date in the past", to: date("2026-12-03"), expectedErr: memo.ErrInvalidDueOn},
		{name: "tomorrow", to: date("2026-12-05"), expectedDue: date("2026-12-05"), expectedPostponed: date("2026-12-05")},
		{name: "its next date", to: date("2027-01-10"), expectedDue: date("2027-01-10")},
	}
	for _, tt := range tests {
		t.Run(`Given an overdue reminder and `+tt.name+`,
		when Postpone method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			m := fixtures.MemoBuilder{StartOn: new("2026-11-10"), NextOn: new("2027-01-10"), Repeat: &month}.Build()

			err := m.Postpone(tt.to, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedDue, m.DueOn())
			require.Equal(t, tt.expectedPostponed, m.PostponedTo())
		})
	}
}

func TestMemo_Do(t *testing.T) {
	t.Parallel()
	doneID := uuid.MustParse("d0d0d0d0-0000-4000-8000-000000000001")
	tests := []struct {
		name             string
		memo             *memo.Memo
		doneOn           care.Date
		expectedErr      error
		expectedFinished bool
		expectedDue      care.Date
		expectedNext     care.Date
	}{
		{name: "a date in the future", memo: fixtures.MemoBuilder{StartOn: new("2026-12-04")}.Build(), doneOn: date("2026-12-05"), expectedErr: memo.ErrInvalidDoneOn},
		{
			name: "a one-off reminder", memo: fixtures.MemoBuilder{StartOn: new("2026-12-04"), TreeIDs: &[]uuid.UUID{pine}, CaseID: &fixtures.DefaultCaseID}.Build(),
			doneOn: today, expectedFinished: true, expectedDue: today,
		},
		{
			name: "a postponed monthly reminder", doneOn: today, expectedDue: date("2026-12-03"), expectedNext: date("2027-01-01"),
			memo: fixtures.MemoBuilder{Repeat: &month, StartOn: new("2026-11-01"), NextOn: new("2026-12-01"), PostponedTo: new("2026-12-03")}.Build(),
		},
		{
			name: "a monthly reminder done late", doneOn: date("2027-01-02"), expectedDue: date("2026-12-01"), expectedNext: date("2027-02-01"),
			memo: fixtures.MemoBuilder{Repeat: &month, StartOn: new("2026-11-01"), NextOn: new("2026-12-01")}.Build(),
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Do method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			on := today
			if tt.expectedErr == nil && tt.doneOn.After(today) {
				on = tt.doneOn
			}
			trees, caseID, title := tt.memo.TreeIDs(), tt.memo.CaseID(), tt.memo.Details().Title

			done, finished, err := tt.memo.Do(doneID, tt.doneOn, on, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedFinished, finished)
			require.Equal(t, doneID, done.ID())
			require.Equal(t, fixtures.DefaultMemoID, done.MemoID())
			require.Equal(t, title, done.Details().Title)
			require.Equal(t, trees, done.TreeIDs())
			require.Equal(t, caseID, done.CaseID())
			require.Equal(t, tt.expectedDue, done.DueOn())
			require.Equal(t, tt.doneOn, done.DoneOn())
			if !finished {
				require.Equal(t, tt.expectedNext, tt.memo.DueOn())
				require.True(t, tt.memo.PostponedTo().IsZero())
			}
		})
	}
}

func TestMemo_Occurrences(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		memo     *memo.Memo
		until    care.Date
		expected []care.Date
	}{
		{name: "a one-off reminder", memo: fixtures.MemoBuilder{StartOn: new("2026-12-20")}.Build(), until: date("2027-03-01"), expected: []care.Date{date("2026-12-20")}},
		{name: "a reminder after the range", memo: fixtures.MemoBuilder{StartOn: new("2027-04-01")}.Build(), until: date("2027-03-01")},
		{
			name: "a postponed monthly reminder", until: date("2027-03-01"),
			memo:     fixtures.MemoBuilder{Repeat: &month, StartOn: new("2026-11-10"), NextOn: new("2026-12-10"), PostponedTo: new("2026-12-12")}.Build(),
			expected: []care.Date{date("2026-12-12"), date("2027-01-10"), date("2027-02-10")},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Occurrences method is called,
		then it returns the expected dates`, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.expected, tt.memo.Occurrences(tt.until, 10))
		})
	}
}

func TestMemo_ReminderSlot(t *testing.T) {
	t.Parallel()
	nine := 9 * time.Hour
	at := time.Date(2026, time.December, 4, 9, 30, 0, 0, time.UTC)
	tests := []struct {
		name        string
		memo        *memo.Memo
		expectedDue bool
	}{
		{name: "a reminder due today not sent", memo: fixtures.MemoBuilder{StartOn: new("2026-12-04")}.Build(), expectedDue: true},
		{name: "a reminder due tomorrow", memo: fixtures.MemoBuilder{StartOn: new("2026-12-05")}.Build()},
		{name: "a reminder due today already sent", memo: fixtures.MemoBuilder{StartOn: new("2026-12-04"), RemindedAt: new(at.Add(-time.Minute))}.Build()},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ReminderSlot method is called,
		then it says whether it is due`, func(t *testing.T) {
			t.Parallel()

			_, due := tt.memo.ReminderSlot(at, nine)

			require.Equal(t, tt.expectedDue, due)
		})
	}
}

func TestMemo_Postponements(t *testing.T) {
	t.Parallel()
	month := fixtures.MustRepeat("month", 1)
	tests := []struct {
		name     string
		change   func(m *memo.Memo) error
		expected int
	}{
		{name: "postponed to a later day", change: func(m *memo.Memo) error { return m.Postpone(date("2026-12-08"), today, now) }, expected: 3},
		{name: "postponed to the same day", change: func(m *memo.Memo) error { return m.Postpone(date("2026-12-07"), today, now) }, expected: 2},
		{name: "done", change: func(m *memo.Memo) error { _, _, err := m.Do(uuid.New(), today, today, now); return err }},
		{name: "edited with the same date", change: func(m *memo.Memo) error {
			return m.Update(new(m.Details()), nil, month, date("2026-12-07"), today, now)
		}, expected: 2},
		{name: "edited with another date", change: func(m *memo.Memo) error {
			return m.Update(new(m.Details()), nil, month, date("2026-12-20"), today, now)
		}},
	}
	for _, tt := range tests {
		t.Run(`Given a reminder postponed twice that is `+tt.name+`,
		when its postponements are read,
		then only a later day adds one and a new occurrence or date starts again`, func(t *testing.T) {
			t.Parallel()
			m := fixtures.MemoBuilder{Repeat: &month, StartOn: new("2026-12-01"), PostponedTo: new("2026-12-07"), Postponements: new(2)}.Build()

			require.NoError(t, tt.change(m))

			require.Equal(t, tt.expected, m.Postponements())
		})
	}
}
