package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	copperID       = uuid.MustParse("d2d2d2d2-0000-4000-8000-000000000001")
	sulphurID      = uuid.MustParse("d2d2d2d2-0000-4000-8000-000000000002")
	limitedID      = uuid.MustParse("d2d2d2d2-0000-4000-8000-000000000003")
	copperStepID   = uuid.MustParse("d2d2d2d2-0000-4000-8000-000000000004")
	sulphurPlanID  = uuid.MustParse("d2d2d2d2-0000-4000-8000-000000000005")
	limitedStepID  = uuid.MustParse("d2d2d2d2-0000-4000-8000-000000000006")
	speciesCheckID = uuid.NewSHA1(caseID, []byte("species-check"))
)

type adviceErrs struct {
	user, visible, schedules, applications, memos, done, find, write error
	stored                                                           *health.Case
	pending                                                          []*memo.Memo
	doneMemos                                                        []*memo.Done
}

func newAdviceDeps(errs *adviceErrs) *app.CaseAdviceDeps {
	hd := newHealthDeps(&healthErrs{user: errs.user, stored: errs.stored})
	once := fixtures.MustRepeat("once", 0)
	return &app.CaseAdviceDeps{
		Users: hd.users, Species: hd.species, Trees: hd.trees, Cases: hd.cases,
		Products: &ProductRepositoryMock{FindVisibleFunc: func(context.Context, uuid.UUID) ([]*product.Product, error) {
			return []*product.Product{
				fixtures.ProductBuilder{ID: &copperID, Name: new("Re-cobre"), Rotation: new(product.Copper)}.Build(),
				fixtures.ProductBuilder{ID: &sulphurID, Name: new("Sulfatodyo"), Rotation: new(product.Sulphur)}.Build(),
				fixtures.ProductBuilder{ID: &limitedID, YearlyLimit: new(1)}.Build(),
			}, errs.visible
		}},
		Applications: &ApplicationRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID, *app.ApplicationFilter) ([]*care.Application, error) {
			return []*care.Application{
				fixtures.ApplicationBuilder{ID: &firstApplied, ProductID: &limitedID, AppliedOn: new("2026-05-01"), TreeIDs: &[]uuid.UUID{bigJuniper, smallJuniper}}.Build(),
			}, errs.applications
		}},
		Schedules: &ScheduleRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*care.Schedule, error) {
			return []*care.Schedule{
				fixtures.ScheduleBuilder{
					ID: &copperStepID, ProductID: &copperID, CaseID: &caseID, TreeIDs: &[]uuid.UUID{bigJuniper},
					NextOn: new("2026-12-08"), Repeat: &once,
				}.Build(),
				fixtures.ScheduleBuilder{
					ID: &limitedStepID, ProductID: &limitedID, CaseID: &caseID, TreeIDs: &[]uuid.UUID{bigJuniper},
					NextOn: new("2026-12-20"), Repeat: &once,
				}.Build(),
				fixtures.ScheduleBuilder{ID: &sulphurPlanID, ProductID: &sulphurID, SpeciesIDs: &[]uuid.UUID{juniperID}, NextOn: new("2026-12-05"), Repeat: &once}.Build(),
			}, errs.schedules
		}},
		Memos: &MemoRepositoryMock{
			FindByOwnerFunc: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]*memo.Memo, error) {
				return errs.pending, errs.memos
			},
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*memo.Memo, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				for _, m := range errs.pending {
					if m.ID() == id {
						return m, nil
					}
				}
				return nil, memo.ErrNotFound
			},
			AddFunc: func(context.Context, *memo.Memo) error { return errs.write },
		},
		DoneMemos: &DoneMemoRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID, uuid.UUID, int) ([]*memo.Done, error) {
			return errs.doneMemos, errs.done
		}},
	}
}

func pendingCheck() *memo.Memo {
	return fixtures.MemoBuilder{ID: &speciesCheckID, OwnerID: &careOwnerID, StartOn: new("2026-12-08")}.Build()
}

func TestCaseAdvice_Handle(t *testing.T) {
	t.Parallel()
	small := []app.NamedRef{{ID: smallJuniper, Name: "Savina petita"}}
	big := app.NamedRef{ID: bigJuniper, Name: "Savina gran"}
	tests := []struct {
		name          string
		query         cqs.Query
		errs          adviceErrs
		expectedErr   error
		expectedCheck app.SpeciesCheckView
		closed        bool
	}{
		{name: "another query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown case", query: app.CaseAdviceQuery{CaseID: uuid.New()}, expectedErr: health.ErrCaseNotFound},
		{name: "a failing user", errs: adviceErrs{user: errTest}, expectedErr: errTest},
		{name: "failing products", errs: adviceErrs{visible: errTest}, expectedErr: errTest},
		{name: "failing schedules", errs: adviceErrs{schedules: errTest}, expectedErr: errTest},
		{name: "failing applications", errs: adviceErrs{applications: errTest}, expectedErr: errTest},
		{name: "failing reminders", errs: adviceErrs{memos: errTest}, expectedErr: errTest},
		{name: "failing done reminders", errs: adviceErrs{done: errTest}, expectedErr: errTest},
		{name: "a closed case", errs: adviceErrs{stored: closedCase()}, closed: true},
		{name: "an open case without the reminder", expectedCheck: app.SpeciesCheckView{Trees: small}},
		{
			name: "an open case with the reminder pending", errs: adviceErrs{pending: []*memo.Memo{pendingCheck()}},
			expectedCheck: app.SpeciesCheckView{Trees: small, MemoID: speciesCheckID, DueOn: "2026-12-08"},
		},
		{
			name: "an open case with the reminder done",
			errs: adviceErrs{doneMemos: []*memo.Done{
				fixtures.DoneMemoBuilder{DoneOn: new("2026-12-09")}.Build(), fixtures.DoneMemoBuilder{MemoID: &speciesCheckID, DoneOn: new("2026-12-01")}.Build(),
			}},
			expectedCheck: app.SpeciesCheckView{Trees: small, DoneOn: "2026-12-01"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when its advice is asked for,
		then it returns the trees to check, the clashes and the yearly counts or the error`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			switch q := query.(type) {
			case nil:
				query = app.CaseAdviceQuery{CaseID: caseID, OwnerID: careOwnerID, Locale: "ca", At: now}
			case app.CaseAdviceQuery:
				q.OwnerID, q.At = careOwnerID, now
				query = q
			}

			got, err := app.NewCaseAdvice(newAdviceDeps(&tt.errs), tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			if tt.closed {
				require.Equal(t, app.CaseAdviceView{}, got)
				return
			}
			require.Equal(t, app.CaseAdviceView{
				Check: tt.expectedCheck,
				Clashes: []app.ClashView{{
					StepID: copperStepID, On: "2026-12-08", Rotation: "copper", OtherID: sulphurPlanID, OtherOn: "2026-12-05", OtherRotation: "sulphur",
					OtherProducts: "Sulfatodyo", Trees: []app.NamedRef{big}, MarginDays: 7,
				}},
				Years: []app.YearCountView{{
					Tree: big, Product: app.NamedRef{ID: limitedID, Name: "Duaxo"}, Year: 2026, Done: 1, Planned: 1, Limit: 1, Over: true,
				}},
			}, got)
		})
	}
}

func TestPlanSpeciesCheck_Handle(t *testing.T) {
	t.Parallel()
	allTrees := fixtures.CaseBuilder{
		ID: &caseID, OwnerID: &careOwnerID, Trees: &[]health.CaseTree{{TreeID: bigJuniper}, {TreeID: smallJuniper}},
	}.Build()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        adviceErrs
		expectedErr error
		added       bool
	}{
		{name: "another command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an empty title", cmd: app.PlanSpeciesCheckCmd{CaseID: caseID}, expectedErr: memo.ErrInvalidTitle},
		{name: "an unknown case", cmd: app.PlanSpeciesCheckCmd{CaseID: uuid.New(), Title: "Check"}, expectedErr: health.ErrCaseNotFound},
		{name: "a closed case", errs: adviceErrs{stored: closedCase()}, expectedErr: health.ErrCaseClosed},
		{name: "a failing user", errs: adviceErrs{user: errTest}, expectedErr: errTest},
		{name: "a failing search", errs: adviceErrs{find: errTest}, expectedErr: errTest},
		{name: "a failing write", errs: adviceErrs{write: errTest}, expectedErr: errTest},
		{name: "a case with every tree of its species", errs: adviceErrs{stored: allTrees}},
		{name: "a reminder already pending", errs: adviceErrs{pending: []*memo.Memo{pendingCheck()}}},
		{name: "a case with another juniper at home", added: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the species check is planned,
		then it adds one reminder a week later for the active trees out of the case or returns the error`, func(t *testing.T) {
			t.Parallel()
			deps := newAdviceDeps(&tt.errs)
			cmd := tt.cmd
			switch c := cmd.(type) {
			case nil:
				cmd = app.PlanSpeciesCheckCmd{CaseID: caseID, OwnerID: careOwnerID, Title: "Check other trees for: Mildew", At: now}
			case app.PlanSpeciesCheckCmd:
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}

			_, err := app.NewPlanSpeciesCheck(deps.Users, deps.Trees, deps.Cases, deps.Memos, tracer()).Handle(t.Context(), cmd)

			memos, ok := deps.Memos.(*MemoRepositoryMock)
			require.True(t, ok)
			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			if !tt.added {
				require.Empty(t, memos.AddCalls())
				return
			}
			require.Len(t, memos.AddCalls(), 1)
			added := memos.AddCalls()[0].M
			require.Equal(t, speciesCheckID, added.ID())
			require.Equal(t, []uuid.UUID{smallJuniper}, added.TreeIDs())
			require.Equal(t, "2026-12-08", added.DueOn().String())
			require.Equal(t, uuid.Nil, added.CaseID())
			require.True(t, added.Repeat().IsOnce())
		})
	}
}
