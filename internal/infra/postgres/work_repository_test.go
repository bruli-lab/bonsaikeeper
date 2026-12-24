//go:build infra

package postgres_test

import (
	"testing"
	"time"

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
	t.Run(`Given a transplant planned for a juniper and an olive and a pruning of the olive,
	when they are listed, edited, done for the juniper and the olive is sold,
	then each done tree gets its work, the rest stay pending and selling a tree drops it from its plans`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		works := postgres.NewWorkRepository(w.pool, tracer())
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		trees := postgres.NewTreeRepository(w.pool, tracer())
		both := sorted(w.bigJuniper.ID(), w.olive1.ID())
		transplant := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &both, DueOn: new("2027-03-10")}.Build()
		pruning := fixtures.PlannedWorkBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.olive1.ID()), Kind: new(work.StructuralPruning), DueOn: new("2027-02-01"),
		}.Build()
		require.NoError(t, planned.Add(t.Context(), transplant))
		require.NoError(t, planned.Add(t.Context(), pruning))
		lost := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &[]uuid.UUID{w.olive1.ID(), uuid.New()}}.Build()
		require.ErrorIs(t, planned.Add(t.Context(), lost), work.ErrInvalidTree)
		_, err := planned.FindByID(t.Context(), lost.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)

		all, err := planned.FindByOwner(t.Context(), w.owner, uuid.Nil)
		require.NoError(t, err)
		require.Len(t, all, 2)
		require.Equal(t, pruning.ID(), all[0].ID())
		require.Equal(t, both, all[1].TreeIDs())
		juniper, err := planned.FindByOwner(t.Context(), w.owner, w.bigJuniper.ID())
		require.NoError(t, err)
		require.Len(t, juniper, 1)
		require.Equal(t, transplant.Details(), juniper[0].Details())
		olive, err := planned.FindByOwner(t.Context(), w.owner, w.olive1.ID())
		require.NoError(t, err)
		require.Len(t, olive, 2)

		details := pruning.Details()
		require.NoError(t, pruning.Update(&details, both, details.On, fixtures.CreatedAt))
		require.NoError(t, planned.Update(t.Context(), pruning))
		found, err := planned.FindByID(t.Context(), pruning.ID())
		require.NoError(t, err)
		require.Equal(t, both, found.TreeIDs())
		require.NoError(t, pruning.Update(&details, []uuid.UUID{w.olive1.ID()}, details.On, fixtures.CreatedAt))
		require.NoError(t, planned.Update(t.Context(), pruning))

		to := fixtures.WorkDetailsBuilder{On: new("2027-03-20")}.Build().On
		require.NoError(t, transplant.Postpone(to, to, fixtures.CreatedAt))
		require.NoError(t, planned.Update(t.Context(), transplant))
		found, err = planned.FindByID(t.Context(), transplant.ID())
		require.NoError(t, err)
		require.Equal(t, "2027-03-20", found.DueOn().String())
		require.Equal(t, 1, found.Postponements())

		doneOn := fixtures.WorkDetailsBuilder{On: new("2026-12-01")}.Build().On
		done, err := found.Do([]uuid.UUID{w.bigJuniper.ID()}, uuid.New, doneOn, doneOn, fixtures.CreatedAt)
		require.NoError(t, err)
		require.NoError(t, planned.Complete(t.Context(), found, done))
		pending, err := planned.FindByID(t.Context(), transplant.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.olive1.ID()}, pending.TreeIDs())
		logged, err := works.FindByID(t.Context(), done[0].ID())
		require.NoError(t, err)
		require.Equal(t, work.Transplant, logged.Details().Kind)
		require.Equal(t, w.bigJuniper.ID(), logged.TreeID())

		treeDetails := w.olive1.Details()
		treeDetails.Status = tree.Sold
		require.NoError(t, w.olive1.Update(&treeDetails, fixtures.CreatedAt))
		require.NoError(t, trees.Update(t.Context(), w.olive1))
		_, err = planned.FindByID(t.Context(), pruning.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)
		_, err = planned.FindByID(t.Context(), transplant.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)
		rest, err := pending.Do(nil, uuid.New, doneOn, doneOn, fixtures.CreatedAt)
		require.NoError(t, err)
		require.ErrorIs(t, planned.Complete(t.Context(), pending, rest), work.ErrPlannedNotFound)

		require.NoError(t, trees.Delete(t.Context(), w.bigJuniper.ID()))
		_, err = works.FindByID(t.Context(), done[0].ID())
		require.ErrorIs(t, err, work.ErrNotFound)
		require.ErrorIs(t, planned.Delete(t.Context(), pruning.ID()), work.ErrPlannedNotFound)
	})
	t.Run(`Given a pruning planned for a juniper and an olive,
	when the juniper is deleted,
	then the plan stays for the olive, and it goes away with the olive`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		trees := postgres.NewTreeRepository(w.pool, tracer())
		both := sorted(w.bigJuniper.ID(), w.olive1.ID())
		pruning := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &both, DueOn: new("2027-02-01")}.Build()
		require.NoError(t, planned.Add(t.Context(), pruning))

		require.NoError(t, trees.Delete(t.Context(), w.bigJuniper.ID()))
		found, err := planned.FindByID(t.Context(), pruning.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.olive1.ID()}, found.TreeIDs())

		require.NoError(t, trees.Delete(t.Context(), w.olive1.ID()))
		_, err = planned.FindByID(t.Context(), pruning.ID())
		require.ErrorIs(t, err, work.ErrPlannedNotFound)
		require.ErrorIs(t, trees.Delete(t.Context(), w.olive1.ID()), tree.ErrNotFound)
	})
	t.Run(`Given planned works of an owner with reminders and of an owner without them,
	when the reminder candidates are listed and one is marked,
	then only the due plans of the owner with reminders are listed and the mark survives an update`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		users := postgres.NewUserRepository(w.pool, tracer())
		owner, err := users.FindByID(t.Context(), w.owner)
		require.NoError(t, err)
		owner.SetReminders(fixtures.MustReminders("bonsai-pau", "09:00", "ca"), fixtures.CreatedAt)
		require.NoError(t, users.Update(t.Context(), owner))
		build := func(ownerID uuid.UUID, dueOn string) *work.Planned {
			p := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &ownerID, TreeID: new(w.bigJuniper.ID()), DueOn: &dueOn}.Build()
			require.NoError(t, planned.Add(t.Context(), p))
			return p
		}
		late := build(w.owner, "2026-12-01")
		today := build(w.owner, "2026-12-05")
		build(w.owner, "2026-12-06")
		build(w.other, "2026-12-01")
		now := time.Date(2026, time.December, 4, 23, 30, 0, 0, time.UTC)

		found, err := planned.FindReminderCandidates(t.Context(), now)

		require.NoError(t, err)
		ids := make([]uuid.UUID, 0, len(found))
		for _, p := range found {
			ids = append(ids, p.ID())
		}
		require.Equal(t, []uuid.UUID{late.ID(), today.ID()}, ids)
		require.True(t, found[0].RemindedAt().IsZero())
		require.NoError(t, planned.MarkReminded(t.Context(), late.ID(), now))
		require.NoError(t, planned.Update(t.Context(), late))
		stored, err := planned.FindByID(t.Context(), late.ID())
		require.NoError(t, err)
		require.True(t, now.Equal(stored.RemindedAt()))
		require.ErrorIs(t, planned.MarkReminded(t.Context(), uuid.New(), now), work.ErrPlannedNotFound)
	})
}
