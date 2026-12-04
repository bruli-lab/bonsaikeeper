//go:build infra

package postgres_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCaseWorks(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case of a juniper and an olive with planned transplants,
	when one is done, a tree leaves the case, the case is closed and then deleted,
	then the done work keeps the case until it is deleted and the plans follow the trees of the open case`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		cases := postgres.NewCaseRepository(w.pool, tracer())
		works := postgres.NewWorkRepository(w.pool, tracer())
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		free := health.Diagnosis{Kind: health.Abiotic, ProblemName: "Yellow tips", Certainty: health.Suspected}
		c := fixtures.CaseBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free,
			Trees: &[]health.CaseTree{{TreeID: w.bigJuniper.ID()}, {TreeID: w.olive1.ID()}},
		}.Build()
		require.NoError(t, cases.Add(t.Context(), c))
		inspection := func(treeID, caseID uuid.UUID) *work.Planned {
			return fixtures.PlannedWorkBuilder{
				ID: new(uuid.New()), OwnerID: &w.owner, TreeID: &treeID, CaseID: &caseID, Kind: new(work.Transplant), DueOn: new("2027-03-01"),
			}.Build()
		}
		juniper, olive, spare := inspection(w.bigJuniper.ID(), c.ID()), inspection(w.olive1.ID(), c.ID()), inspection(w.bigJuniper.ID(), c.ID())
		both := fixtures.PlannedWorkBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: new(sorted(w.bigJuniper.ID(), w.olive1.ID())), CaseID: new(c.ID()), DueOn: new("2027-03-01"),
		}.Build()
		for _, p := range []*work.Planned{juniper, olive, spare, both} {
			require.NoError(t, planned.Add(t.Context(), p))
		}
		require.ErrorIs(t, planned.Add(t.Context(), inspection(w.olive1.ID(), uuid.New())), health.ErrCaseNotFound)

		found, err := planned.FindByID(t.Context(), juniper.ID())
		require.NoError(t, err)
		require.Equal(t, c.ID(), found.CaseID())
		require.Equal(t, work.Transplant, found.Details().Kind)
		doneOn := fixtures.WorkDetailsBuilder{On: new("2026-12-01")}.Build().On
		done, err := found.Do(nil, uuid.New, doneOn, doneOn, fixtures.CreatedAt)
		require.NoError(t, err)
		require.NoError(t, planned.Complete(t.Context(), found, done))
		logged, err := works.FindByID(t.Context(), done[0].ID())
		require.NoError(t, err)
		require.Equal(t, c.ID(), logged.CaseID())

		require.NoError(t, c.Update([]uuid.UUID{w.bigJuniper.ID()}, new(c.Data().Details), health.DateOf(fixtures.CreatedAt), fixtures.CreatedAt))
		require.NoError(t, cases.Update(t.Context(), c, nil))
		_, err = planned.FindByID(t.Context(), olive.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)
		_, err = planned.FindByID(t.Context(), spare.ID())
		require.NoError(t, err)
		kept, err := planned.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, kept.TreeIDs())

		today := health.DateOf(fixtures.CreatedAt)
		require.NoError(t, c.Close(today, map[uuid.UUID]health.Result{w.bigJuniper.ID(): health.Improved}, health.Text{}, today, fixtures.CreatedAt))
		require.NoError(t, cases.Update(t.Context(), c, nil))
		_, err = planned.FindByID(t.Context(), spare.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)

		require.NoError(t, cases.Delete(t.Context(), c.ID()))
		stays, err := works.FindByID(t.Context(), done[0].ID())
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, stays.CaseID())
	})
}
