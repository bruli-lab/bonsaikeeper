package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	memoID     = uuid.MustParse("c1c1c1c1-0000-4000-8000-000000000001")
	doneMemoID = uuid.MustParse("c1c1c1c1-0000-4000-8000-000000000002")
	monthly    = fixtures.MustRepeat("month", 1)
	validMemo  = app.MemoInput{Title: " Look at the  roots ", TreeIDs: []uuid.UUID{balconyOlive}, On: "2026-12-10", Repeat: app.RepeatInput{Unit: "once"}}
)

func withMemoInput(change func(*app.MemoInput)) app.MemoInput {
	in := validMemo
	change(&in)
	return in
}

type memoErrs struct {
	user, trees, find, write, list error
	owner                          uuid.UUID
	caseID                         uuid.UUID
	trees2                         []uuid.UUID
}

type memoDeps struct {
	users *UserRepositoryMock
	trees *TreeRepositoryMock
	memos *MemoRepositoryMock
	done  *DoneMemoRepositoryMock
}

func storedMemo(owner, caseID uuid.UUID, trees []uuid.UUID) *memo.Memo {
	if trees == nil {
		trees = []uuid.UUID{balconyOlive}
	}
	return fixtures.MemoBuilder{
		ID: &memoID, OwnerID: &owner, TreeIDs: &trees, CaseID: &caseID, Repeat: &monthly, StartOn: new("2026-11-01"), NextOn: new("2026-12-01"),
	}.Build()
}

func newMemoDeps(errs *memoErrs) memoDeps {
	owner := careOwnerID
	if errs.owner != uuid.Nil {
		owner = errs.owner
	}
	work := newWorkDeps(&workErrs{user: errs.user, trees: errs.trees})
	return memoDeps{
		users: work.users,
		trees: work.trees,
		memos: &MemoRepositoryMock{
			FindByIDFunc: func(context.Context, uuid.UUID) (*memo.Memo, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				return storedMemo(owner, errs.caseID, errs.trees2), nil
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]*memo.Memo, error) {
				if errs.list != nil {
					return nil, errs.list
				}
				return []*memo.Memo{storedMemo(owner, errs.caseID, errs.trees2)}, nil
			},
			AddFunc:      func(context.Context, *memo.Memo) error { return errs.write },
			UpdateFunc:   func(context.Context, *memo.Memo) error { return errs.write },
			DeleteFunc:   func(context.Context, uuid.UUID) error { return errs.write },
			CompleteFunc: func(context.Context, *memo.Memo, *memo.Done, bool) error { return errs.write },
		},
		done: &DoneMemoRepositoryMock{
			FindByIDFunc: func(context.Context, uuid.UUID) (*memo.Done, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				return fixtures.DoneMemoBuilder{ID: &doneMemoID, OwnerID: &owner}.Build(), nil
			},
			FindByOwnerFunc: func(_ context.Context, _, _ uuid.UUID, limit int) ([]*memo.Done, error) {
				if errs.list != nil {
					return nil, errs.list
				}
				all := []*memo.Done{
					fixtures.DoneMemoBuilder{ID: &doneMemoID, OwnerID: &owner, TreeIDs: &[]uuid.UUID{balconyOlive}, DoneOn: new("2026-11-25")}.Build(),
					fixtures.DoneMemoBuilder{ID: new(uuid.New()), OwnerID: &owner, Title: new("Buy akadama"), DoneOn: new("2026-11-02")}.Build(),
				}
				if limit > 0 && limit < len(all) {
					all = all[:limit]
				}
				return all, nil
			},
			DeleteFunc: func(context.Context, uuid.UUID) error { return errs.write },
		},
	}
}

func TestCreateMemo_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cmd           cqs.Command
		errs          memoErrs
		stored        *health.Case
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "no title", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.Title = " " })}, expectedErr: memo.ErrInvalidTitle},
		{name: "invalid notes", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.Notes = "a\x00" })}, expectedErr: memo.ErrInvalidNotes},
		{name: "an invalid date", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.On = "soon" })}, expectedErr: memo.ErrInvalidDueOn},
		{name: "a date in the past", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.On = "2026-11-30" })}, expectedErr: memo.ErrInvalidDueOn},
		{
			name: "an invalid repetition", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.Repeat = app.RepeatInput{Unit: "decade"} })},
			expectedErr: care.ErrInvalidRepeat,
		},
		{
			name: "a tree of someone else", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = []uuid.UUID{uuid.New()} })},
			expectedErr: memo.ErrInvalidTree,
		},
		{
			name: "a sold tree", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = []uuid.UUID{soldJuniper} })},
			expectedErr: memo.ErrInactiveTree,
		},
		{
			name: "a case reminder without trees", cmd: app.CreateMemoCmd{CaseID: caseID, Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = nil })},
			expectedErr: memo.ErrNoCaseTrees,
		},
		{
			name: "a case of someone else", cmd: app.CreateMemoCmd{CaseID: uuid.New(), Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = []uuid.UUID{bigJuniper} })},
			expectedErr: health.ErrCaseNotFound,
		},
		{
			name: "a closed case", cmd: app.CreateMemoCmd{CaseID: caseID, Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = []uuid.UUID{bigJuniper} })},
			stored: closedCase(), expectedErr: health.ErrCaseClosed,
		},
		{
			name: "a tree outside the case", cmd: app.CreateMemoCmd{CaseID: caseID, Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = []uuid.UUID{smallJuniper} })},
			expectedErr: health.ErrTreeNotInCase,
		},
		{name: "a failing tree lookup", cmd: app.CreateMemoCmd{Input: validMemo}, errs: memoErrs{trees: errTest}, expectedErr: errTest},
		{name: "a failing user lookup", cmd: app.CreateMemoCmd{Input: validMemo}, errs: memoErrs{user: errTest}, expectedErr: errTest},
		{name: "a failing write", cmd: app.CreateMemoCmd{Input: validMemo}, errs: memoErrs{write: errTest}, expectedErr: errTest},
		{name: "a reminder without trees", cmd: app.CreateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = nil })}},
		{name: "a reminder for the olive", cmd: app.CreateMemoCmd{Input: validMemo}, expectedTrees: []uuid.UUID{balconyOlive}},
		{
			name: "a monthly reminder of the case", expectedTrees: []uuid.UUID{bigJuniper},
			cmd: app.CreateMemoCmd{CaseID: caseID, Input: withMemoInput(func(in *app.MemoInput) {
				in.TreeIDs, in.Repeat = []uuid.UUID{bigJuniper}, app.RepeatInput{Unit: "month", Every: 1, MonthBy: "day"}
			})},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&tt.errs)
			cases := newHealthDeps(&healthErrs{stored: tt.stored}).cases
			cmd := tt.cmd
			if c, ok := cmd.(app.CreateMemoCmd); ok {
				c.ID, c.OwnerID, c.At = memoID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewCreateMemo(deps.users, deps.trees, cases, deps.memos, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.errs.write == nil {
					require.Empty(t, deps.memos.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			saved := deps.memos.AddCalls()[0].M
			require.Equal(t, memoID, saved.ID())
			require.Equal(t, "Look at the roots", saved.Details().Title.String())
			require.Equal(t, tt.expectedTrees, saved.TreeIDs())
			require.Equal(t, cmd.(app.CreateMemoCmd).CaseID, saved.CaseID())
		})
	}
}

func TestUpdateMemo_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         app.UpdateMemoCmd
		errs        memoErrs
		expectedErr error
	}{
		{name: "a missing reminder", cmd: app.UpdateMemoCmd{Input: validMemo}, errs: memoErrs{find: memo.ErrNotFound}, expectedErr: memo.ErrNotFound},
		{name: "a reminder of someone else", cmd: app.UpdateMemoCmd{Input: validMemo}, errs: memoErrs{owner: strangerID}, expectedErr: memo.ErrNotFound},
		{
			name: "an added sold tree", cmd: app.UpdateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = []uuid.UUID{balconyOlive, soldJuniper} })},
			expectedErr: memo.ErrInactiveTree,
		},
		{
			name: "a case reminder left without trees", cmd: app.UpdateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = nil })},
			errs: memoErrs{caseID: caseID, trees2: []uuid.UUID{bigJuniper}}, expectedErr: memo.ErrNoCaseTrees,
		},
		{name: "a failing write", cmd: app.UpdateMemoCmd{Input: validMemo}, errs: memoErrs{write: errTest}, expectedErr: errTest},
		{name: "a new title and no trees", cmd: app.UpdateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) { in.TreeIDs = nil })}},
		{
			name: "the overdue date kept", cmd: app.UpdateMemoCmd{Input: withMemoInput(func(in *app.MemoInput) {
				in.On, in.Repeat = "2026-12-01", app.RepeatInput{Unit: "month", Every: 1, MonthBy: "day"}
			})},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&tt.errs)
			cmd := tt.cmd
			cmd.ID, cmd.OwnerID, cmd.At = memoID, careOwnerID, now

			_, err := app.NewUpdateMemo(deps.users, deps.trees, newHealthDeps(&healthErrs{}).cases, deps.memos, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.errs.write == nil {
					require.Empty(t, deps.memos.UpdateCalls())
				}
				return
			}
			require.NoError(t, err)
			saved := deps.memos.UpdateCalls()[0].M
			require.Equal(t, "Look at the roots", saved.Details().Title.String())
			require.Equal(t, cmd.Input.TreeIDs, saved.TreeIDs())
		})
	}
}

func TestPostponeMemo_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         app.PostponeMemoCmd
		errs        memoErrs
		expectedErr error
		expectedDue string
	}{
		{name: "a reminder of someone else", errs: memoErrs{owner: strangerID}, expectedErr: memo.ErrNotFound},
		{name: "an outdated due date", cmd: app.PostponeMemoCmd{ExpectedDueOn: "2026-11-01"}, expectedErr: care.ErrReminderOutdated},
		{name: "an invalid date", cmd: app.PostponeMemoCmd{To: "later"}, expectedErr: memo.ErrInvalidDueOn},
		{name: "a date in the past", cmd: app.PostponeMemoCmd{To: "2026-11-30"}, expectedErr: memo.ErrInvalidDueOn},
		{name: "a failing write", errs: memoErrs{write: errTest}, expectedErr: errTest},
		{name: "tomorrow by default", cmd: app.PostponeMemoCmd{ExpectedDueOn: "2026-12-01"}, expectedDue: "2026-12-02"},
		{name: "a chosen date", cmd: app.PostponeMemoCmd{To: "2026-12-08"}, expectedDue: "2026-12-08"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&tt.errs)
			cmd := tt.cmd
			cmd.ID, cmd.OwnerID, cmd.At = memoID, careOwnerID, now

			_, err := app.NewPostponeMemo(deps.users, deps.memos, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedDue, deps.memos.UpdateCalls()[0].M.DueOn().String())
		})
	}
}

func TestDoMemo_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		cmd          app.DoMemoCmd
		errs         memoErrs
		expectedErr  error
		expectedDone string
	}{
		{name: "a reminder of someone else", errs: memoErrs{owner: strangerID}, expectedErr: memo.ErrNotFound},
		{name: "an invalid date", cmd: app.DoMemoCmd{DoneOn: "yesterday"}, expectedErr: memo.ErrInvalidDoneOn},
		{name: "a date in the future", cmd: app.DoMemoCmd{DoneOn: "2026-12-02"}, expectedErr: memo.ErrInvalidDoneOn},
		{name: "a failing write", errs: memoErrs{write: errTest}, expectedErr: errTest},
		{name: "done today", expectedDone: "2026-12-01"},
		{name: "done yesterday", cmd: app.DoMemoCmd{DoneOn: "2026-11-30"}, expectedDone: "2026-11-30"},
	}
	for _, tt := range tests {
		t.Run(`Given a monthly reminder and `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&tt.errs)
			cmd := tt.cmd
			cmd.ID, cmd.OwnerID, cmd.DoneID, cmd.At = memoID, careOwnerID, doneMemoID, now

			_, err := app.NewDoMemo(deps.users, deps.memos, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.errs.write == nil {
					require.Empty(t, deps.memos.CompleteCalls())
				}
				return
			}
			require.NoError(t, err)
			call := deps.memos.CompleteCalls()[0]
			require.False(t, call.Finished)
			require.Equal(t, doneMemoID, call.Done.ID())
			require.Equal(t, tt.expectedDone, call.Done.DoneOn().String())
			require.Equal(t, "2026-12-01", call.Done.DueOn().String())
			require.Equal(t, "2027-01-01", call.M.DueOn().String())
		})
	}
}

func TestDeleteMemo_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		errs        memoErrs
		expectedErr error
	}{
		{name: "a missing reminder", errs: memoErrs{find: memo.ErrNotFound}, expectedErr: memo.ErrNotFound},
		{name: "a reminder of someone else", errs: memoErrs{owner: strangerID}, expectedErr: memo.ErrNotFound},
		{name: "a failing delete", errs: memoErrs{write: errTest}, expectedErr: errTest},
		{name: "an own reminder"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&tt.errs)

			_, err := app.NewDeleteMemo(deps.memos, tracer()).Handle(t.Context(), app.DeleteMemoCmd{ID: memoID, OwnerID: careOwnerID})

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, memoID, deps.memos.DeleteCalls()[0].ID)
		})
	}
}

func TestDeleteDoneMemo_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		errs        memoErrs
		expectedErr error
	}{
		{name: "a missing done reminder", errs: memoErrs{find: memo.ErrDoneNotFound}, expectedErr: memo.ErrDoneNotFound},
		{name: "a done reminder of someone else", errs: memoErrs{owner: strangerID}, expectedErr: memo.ErrDoneNotFound},
		{name: "a failing delete", errs: memoErrs{write: errTest}, expectedErr: errTest},
		{name: "an own done reminder"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&tt.errs)

			_, err := app.NewDeleteDoneMemo(deps.done, tracer()).Handle(t.Context(), app.DeleteDoneMemoCmd{ID: doneMemoID, OwnerID: careOwnerID})

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, doneMemoID, deps.done.DeleteCalls()[0].ID)
		})
	}
}

func TestMemoQueries_Handle(t *testing.T) {
	t.Parallel()
	t.Run(`Given a monthly reminder of the olive,
	when ListMemos and FindMemo are handled,
	then they return its view with the tree names and the next dates`, func(t *testing.T) {
		t.Parallel()
		deps := newMemoDeps(&memoErrs{})

		listed, err := app.NewListMemos(deps.trees, deps.memos, tracer()).Handle(t.Context(), app.ListMemosQuery{OwnerID: careOwnerID, TreeID: balconyOlive})
		require.NoError(t, err)
		found, err := app.NewFindMemo(deps.trees, deps.memos, tracer()).Handle(t.Context(), app.FindMemoQuery{ID: memoID, OwnerID: careOwnerID})
		require.NoError(t, err)

		views, ok := listed.([]app.MemoView)
		require.True(t, ok)
		require.Len(t, views, 1)
		require.Equal(t, "Look at the roots", views[0].Title)
		require.Equal(t, "Ullastre del balcó", views[0].TreeNames())
		require.Equal(t, "2026-12-01", views[0].DueOn)
		require.Equal(t, "month", views[0].Unit)
		require.Equal(t, balconyOlive, deps.memos.FindByOwnerCalls()[0].TreeID)
		v, ok := found.(app.MemoView)
		require.True(t, ok)
		require.Equal(t, []string{"2026-12-01", "2027-01-01", "2027-02-01"}, v.Upcoming[:3])
	})
	t.Run(`Given a reminder of someone else,
	when FindMemo is handled,
	then it returns not found`, func(t *testing.T) {
		t.Parallel()
		deps := newMemoDeps(&memoErrs{owner: strangerID})

		_, err := app.NewFindMemo(deps.trees, deps.memos, tracer()).Handle(t.Context(), app.FindMemoQuery{ID: memoID, OwnerID: careOwnerID})

		require.ErrorIs(t, err, memo.ErrNotFound)
	})
	tests := []struct {
		name          string
		limit         int
		expectedCount int
		expectedMore  bool
		expectedLimit int
	}{
		{name: "a limit lower than the done ones", limit: 1, expectedCount: 1, expectedMore: true, expectedLimit: 2},
		{name: "no limit", expectedCount: 2},
	}
	for _, tt := range tests {
		t.Run(`Given two done reminders and `+tt.name+`,
		when ListDoneMemos is handled,
		then it says whether there are more`, func(t *testing.T) {
			t.Parallel()
			deps := newMemoDeps(&memoErrs{})

			result, err := app.NewListDoneMemos(deps.trees, deps.done, tracer()).Handle(t.Context(), app.ListDoneMemosQuery{OwnerID: careOwnerID, Limit: tt.limit})

			require.NoError(t, err)
			view, ok := result.(app.DoneMemosView)
			require.True(t, ok)
			require.Len(t, view.Items, tt.expectedCount)
			require.Equal(t, tt.expectedMore, view.More)
			require.Equal(t, tt.expectedLimit, deps.done.FindByOwnerCalls()[0].Limit)
			require.Equal(t, "Ullastre del balcó", view.Items[0].TreeNames())
		})
	}
}
