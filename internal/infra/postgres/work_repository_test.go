//go:build infra

package postgres_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWorkRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given a juniper and an olive,
	when works are added, listed by owner and tree, updated and deleted,
	then the repository keeps them per tree, newest first`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		works := postgres.NewWorkRepository(w.pool, tracer())
		pruning := fixtures.WorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.bigJuniper.ID()), DoneOn: new("2026-11-01")}.Build()
		transplant := fixtures.WorkBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.olive1.ID()), Kind: new(work.Transplant), DoneOn: new("2026-11-20"), Notes: new("Akadama and pumice"),
		}.Build()
		require.NoError(t, works.Add(t.Context(), pruning))
		require.NoError(t, works.Add(t.Context(), transplant))
		lost := fixtures.WorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(uuid.New())}.Build()
		require.ErrorIs(t, works.Add(t.Context(), lost), work.ErrInvalidTree)

		all, err := works.FindByOwner(t.Context(), w.owner, uuid.Nil)
		require.NoError(t, err)
		require.Len(t, all, 2)
		require.Equal(t, transplant.ID(), all[0].ID())
		require.Equal(t, transplant.Details(), all[0].Details())
		olive, err := works.FindByOwner(t.Context(), w.owner, w.olive1.ID())
		require.NoError(t, err)
		require.Len(t, olive, 1)
		none, err := works.FindByOwner(t.Context(), w.other, uuid.Nil)
		require.NoError(t, err)
		require.Empty(t, none)

		details := fixtures.WorkDetailsBuilder{Kind: new(work.Defoliation), On: new("2026-06-10"), Notes: new("")}.Build()
		require.NoError(t, pruning.Update(&details, details.On, fixtures.CreatedAt))
		require.NoError(t, works.Update(t.Context(), pruning))
		found, err := works.FindByID(t.Context(), pruning.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())

		require.NoError(t, works.Delete(t.Context(), pruning.ID()))
		_, err = works.FindByID(t.Context(), pruning.ID())
		require.ErrorIs(t, err, work.ErrNotFound)
		require.ErrorIs(t, works.Delete(t.Context(), pruning.ID()), work.ErrNotFound)
		require.ErrorIs(t, works.Update(t.Context(), pruning), work.ErrNotFound)
	})
}

func TestPlannedWorkRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given planned works on a juniper and an olive,
	when they are listed, postponed, done and the olive is sold,
	then doing one logs the work and drops the plan, and selling a tree drops its plans`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		works := postgres.NewWorkRepository(w.pool, tracer())
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		trees := postgres.NewTreeRepository(w.pool, tracer())
		transplant := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.bigJuniper.ID()), DueOn: new("2027-03-10")}.Build()
		pruning := fixtures.PlannedWorkBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.olive1.ID()), Kind: new(work.StructuralPruning), DueOn: new("2027-02-01"),
		}.Build()
		require.NoError(t, planned.Add(t.Context(), transplant))
		require.NoError(t, planned.Add(t.Context(), pruning))
		lost := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(uuid.New())}.Build()
		require.ErrorIs(t, planned.Add(t.Context(), lost), work.ErrInvalidTree)

		all, err := planned.FindByOwner(t.Context(), w.owner, uuid.Nil)
		require.NoError(t, err)
		require.Len(t, all, 2)
		require.Equal(t, pruning.ID(), all[0].ID())
		juniper, err := planned.FindByOwner(t.Context(), w.owner, w.bigJuniper.ID())
		require.NoError(t, err)
		require.Len(t, juniper, 1)
		require.Equal(t, transplant.Details(), juniper[0].Details())

		to := fixtures.WorkDetailsBuilder{On: new("2027-03-20")}.Build().On
		require.NoError(t, transplant.Postpone(to, to, fixtures.CreatedAt))
		require.NoError(t, planned.Update(t.Context(), transplant))
		found, err := planned.FindByID(t.Context(), transplant.ID())
		require.NoError(t, err)
		require.Equal(t, "2027-03-20", found.DueOn().String())

		doneOn := fixtures.WorkDetailsBuilder{On: new("2026-12-01")}.Build().On
		done, err := found.Do(uuid.New(), doneOn, doneOn, fixtures.CreatedAt)
		require.NoError(t, err)
		require.NoError(t, planned.Complete(t.Context(), found, done))
		_, err = planned.FindByID(t.Context(), transplant.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)
		logged, err := works.FindByID(t.Context(), done.ID())
		require.NoError(t, err)
		require.Equal(t, work.Transplant, logged.Details().Kind)
		require.ErrorIs(t, planned.Complete(t.Context(), found, done), work.ErrPlannedNotFound)

		details := w.olive1.Details()
		details.Status = tree.Sold
		require.NoError(t, w.olive1.Update(&details, fixtures.CreatedAt))
		require.NoError(t, trees.Update(t.Context(), w.olive1))
		_, err = planned.FindByID(t.Context(), pruning.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)

		require.NoError(t, trees.Delete(t.Context(), w.bigJuniper.ID()))
		_, err = works.FindByID(t.Context(), done.ID())
		require.ErrorIs(t, err, work.ErrNotFound)
		require.ErrorIs(t, planned.Delete(t.Context(), pruning.ID()), work.ErrPlannedNotFound)
	})
}
