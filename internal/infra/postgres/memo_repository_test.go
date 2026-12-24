//go:build infra

package postgres_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func memoIDs(memos []*memo.Memo) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(memos))
	for _, m := range memos {
		ids = append(ids, m.ID())
	}
	return ids
}

func doneMemoIDs(done []*memo.Done) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(done))
	for _, d := range done {
		ids = append(ids, d.ID())
	}
	return ids
}

func TestMemoRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given reminders of an owner with and without trees and a reminder of someone else,
	when they are added, listed, updated, done and deleted,
	then the pending and the done ones are stored and listed by tree and by date`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		memos := postgres.NewMemoRepository(w.pool, tracer())
		done := postgres.NewDoneMemoRepository(w.pool, tracer())
		weekly := fixtures.MemoBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Title: new("Look at the moss"), Notes: new("North side"),
			TreeIDs: new(sorted(w.bigJuniper.ID(), w.olive1.ID())), Repeat: new(fixtures.MustRepeat("week", 1)),
		}.Build()
		akadama := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Title: new("Buy akadama"), StartOn: new("2027-01-05")}.Build()
		olive := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &[]uuid.UUID{w.olive1.ID()}, StartOn: new("2027-02-01")}.Build()
		foreign := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.other}.Build()
		for _, m := range []*memo.Memo{weekly, akadama, olive, foreign} {
			require.NoError(t, memos.Add(t.Context(), m))
		}
		require.ErrorIs(t, memos.Add(t.Context(), fixtures.MemoBuilder{ID: new(uuid.New()), TreeIDs: &[]uuid.UUID{uuid.New()}, OwnerID: &w.owner}.Build()),
			memo.ErrInvalidTree)
		require.ErrorIs(t, memos.Add(t.Context(), fixtures.MemoBuilder{ID: new(uuid.New()), CaseID: new(uuid.New()), OwnerID: &w.owner}.Build()),
			health.ErrCaseNotFound)

		all, err := memos.FindByOwner(t.Context(), w.owner, uuid.Nil, uuid.Nil)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{akadama.ID(), weekly.ID(), olive.ID()}, memoIDs(all))
		ofOlive, err := memos.FindByOwner(t.Context(), w.owner, w.olive1.ID(), uuid.Nil)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{weekly.ID(), olive.ID()}, memoIDs(ofOlive))

		found, err := memos.FindByID(t.Context(), weekly.ID())
		require.NoError(t, err)
		require.Equal(t, "Look at the moss", found.Details().Title.String())
		require.Equal(t, "North side", found.Details().Notes.String())
		require.Equal(t, sorted(w.bigJuniper.ID(), w.olive1.ID()), found.TreeIDs())
		require.Equal(t, "week", found.Repeat().Unit().String())
		require.Equal(t, "2027-01-10", found.DueOn().String())

		today := date(t, "2027-01-10")
		require.NoError(t, found.Postpone(date(t, "2027-01-11"), today, fixtures.CreatedAt))
		require.NoError(t, memos.Update(t.Context(), found))
		postponed, err := memos.FindByID(t.Context(), weekly.ID())
		require.NoError(t, err)
		require.Equal(t, "2027-01-11", postponed.DueOn().String())
		require.Equal(t, 1, postponed.Postponements())

		first, finished, err := postponed.Do(uuid.New(), today, today, fixtures.CreatedAt)
		require.NoError(t, err)
		require.False(t, finished)
		require.NoError(t, memos.Complete(t.Context(), postponed, first, finished))
		next, err := memos.FindByID(t.Context(), weekly.ID())
		require.NoError(t, err)
		require.Equal(t, "2027-01-17", next.DueOn().String())
		require.Zero(t, next.Postponements())
		stored, err := done.FindByID(t.Context(), first.ID())
		require.NoError(t, err)
		require.Equal(t, weekly.ID(), stored.MemoID())
		require.Equal(t, "Look at the moss", stored.Details().Title.String())
		require.Equal(t, sorted(w.bigJuniper.ID(), w.olive1.ID()), stored.TreeIDs())
		require.Equal(t, "2027-01-11", stored.DueOn().String())
		require.Equal(t, "2027-01-10", stored.DoneOn().String())

		bought, finished, err := akadama.Do(uuid.New(), today, today, fixtures.CreatedAt)
		require.NoError(t, err)
		require.True(t, finished)
		require.NoError(t, memos.Complete(t.Context(), akadama, bought, finished))
		_, err = memos.FindByID(t.Context(), akadama.ID())
		require.ErrorIs(t, err, memo.ErrNotFound)
		_, err = done.FindByID(t.Context(), bought.ID())
		require.NoError(t, err)

		require.NoError(t, memos.Delete(t.Context(), weekly.ID()))
		require.ErrorIs(t, memos.Delete(t.Context(), weekly.ID()), memo.ErrNotFound)
		require.ErrorIs(t, memos.Update(t.Context(), weekly), memo.ErrNotFound)
		kept, err := done.FindByOwner(t.Context(), w.owner, uuid.Nil, 0)
		require.NoError(t, err)
		require.ElementsMatch(t, []uuid.UUID{first.ID(), bought.ID()}, doneMemoIDs(kept))
	})
	t.Run(`Given reminders of an owner with reminders and of an owner without them,
	when the reminder candidates are listed and one is marked,
	then only the due reminders of the owner with reminders are listed and the mark survives an update`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		memos := postgres.NewMemoRepository(w.pool, tracer())
		users := postgres.NewUserRepository(w.pool, tracer())
		owner, err := users.FindByID(t.Context(), w.owner)
		require.NoError(t, err)
		owner.SetReminders(fixtures.MustReminders("bonsai-pau", "09:00", "ca"), fixtures.CreatedAt)
		require.NoError(t, users.Update(t.Context(), owner))
		build := func(ownerID uuid.UUID, startOn string) *memo.Memo {
			m := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &ownerID, StartOn: &startOn}.Build()
			require.NoError(t, memos.Add(t.Context(), m))
			return m
		}
		late := build(w.owner, "2026-12-01")
		today := build(w.owner, "2026-12-05")
		build(w.owner, "2026-12-06")
		build(w.other, "2026-12-01")
		now := time.Date(2026, time.December, 4, 23, 30, 0, 0, time.UTC)

		found, err := memos.FindReminderCandidates(t.Context(), now)

		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{late.ID(), today.ID()}, memoIDs(found))
		require.True(t, found[0].RemindedAt().IsZero())
		require.NoError(t, memos.MarkReminded(t.Context(), late.ID(), now))
		require.NoError(t, memos.Update(t.Context(), late))
		stored, err := memos.FindByID(t.Context(), late.ID())
		require.NoError(t, err)
		require.True(t, now.Equal(stored.RemindedAt()))
		require.ErrorIs(t, memos.MarkReminded(t.Context(), uuid.New(), now), memo.ErrNotFound)
	})
}

func TestDoneMemoRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given done reminders of an owner, one of them of a case, and one of someone else,
	when they are listed with and without a limit and by case, and one is deleted,
	then they come newest first and the deleted one is gone`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		cases := postgres.NewCaseRepository(w.pool, tracer())
		memos := postgres.NewMemoRepository(w.pool, tracer())
		done := postgres.NewDoneMemoRepository(w.pool, tracer())
		free := health.Diagnosis{Kind: health.Abiotic, ProblemName: "Yellow tips", Certainty: health.Suspected}
		c := fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free, Trees: &[]health.CaseTree{{TreeID: w.bigJuniper.ID()}}}.Build()
		require.NoError(t, cases.Add(t.Context(), c))
		complete := func(ownerID, caseID uuid.UUID, treeIDs []uuid.UUID, doneOn string) *memo.Done {
			m := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &ownerID, CaseID: &caseID, TreeIDs: &treeIDs, StartOn: new("2026-11-01")}.Build()
			require.NoError(t, memos.Add(t.Context(), m))
			on := date(t, doneOn)
			d, finished, err := m.Do(uuid.New(), on, on, fixtures.CreatedAt)
			require.NoError(t, err)
			require.NoError(t, memos.Complete(t.Context(), m, d, finished))
			return d
		}
		oldest := complete(w.owner, uuid.Nil, nil, "2026-11-02")
		ofCase := complete(w.owner, c.ID(), []uuid.UUID{w.bigJuniper.ID()}, "2026-11-20")
		newest := complete(w.owner, uuid.Nil, []uuid.UUID{w.olive1.ID()}, "2026-12-01")
		complete(w.other, uuid.Nil, nil, "2026-12-02")

		latest, err := done.FindByOwner(t.Context(), w.owner, uuid.Nil, 2)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{newest.ID(), ofCase.ID()}, doneMemoIDs(latest))
		all, err := done.FindByOwner(t.Context(), w.owner, uuid.Nil, 0)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{newest.ID(), ofCase.ID(), oldest.ID()}, doneMemoIDs(all))
		byCase, err := done.FindByOwner(t.Context(), w.owner, c.ID(), 0)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{ofCase.ID()}, doneMemoIDs(byCase))

		require.NoError(t, done.Delete(t.Context(), oldest.ID()))
		_, err = done.FindByID(t.Context(), oldest.ID())
		require.ErrorIs(t, err, memo.ErrDoneNotFound)
		require.ErrorIs(t, done.Delete(t.Context(), oldest.ID()), memo.ErrDoneNotFound)

		require.NoError(t, cases.Delete(t.Context(), c.ID()))
		orphan, err := done.FindByID(t.Context(), ofCase.ID())
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, orphan.CaseID())
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, orphan.TreeIDs())
	})
}

func TestMemoCleaning(t *testing.T) {
	t.Parallel()
	t.Run(`Given reminders of two trees, of one tree and without trees, and a done reminder,
	when a tree is sold, the other is marked as deleted and then purged,
	then the trees leave the pending reminders, the empty ones are deleted and the done one stays`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		trees := postgres.NewTreeRepository(w.pool, tracer())
		memos := postgres.NewMemoRepository(w.pool, tracer())
		done := postgres.NewDoneMemoRepository(w.pool, tracer())
		both := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: new(sorted(w.bigJuniper.ID(), w.olive1.ID()))}.Build()
		olive := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &[]uuid.UUID{w.olive1.ID()}}.Build()
		free := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner}.Build()
		juniper := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &[]uuid.UUID{w.bigJuniper.ID()}, StartOn: new("2026-11-01")}.Build()
		for _, m := range []*memo.Memo{both, olive, free, juniper} {
			require.NoError(t, memos.Add(t.Context(), m))
		}
		on := date(t, "2026-11-02")
		looked, finished, err := juniper.Do(uuid.New(), on, on, fixtures.CreatedAt)
		require.NoError(t, err)
		require.NoError(t, memos.Complete(t.Context(), juniper, looked, finished))

		details := w.olive1.Details()
		details.Status = tree.Sold
		require.NoError(t, w.olive1.Update(&details, fixtures.CreatedAt))
		require.NoError(t, trees.Update(t.Context(), w.olive1))
		left, err := memos.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, left.TreeIDs())
		_, err = memos.FindByID(t.Context(), olive.ID())
		require.ErrorIs(t, err, memo.ErrNotFound)

		w.bigJuniper.Delete(fixtures.CreatedAt)
		require.NoError(t, trees.MarkDeleted(t.Context(), w.bigJuniper))
		_, err = memos.FindByID(t.Context(), both.ID())
		require.ErrorIs(t, err, memo.ErrNotFound)
		_, err = memos.FindByID(t.Context(), free.ID())
		require.NoError(t, err)
		kept, err := done.FindByID(t.Context(), looked.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, kept.TreeIDs())

		require.NoError(t, trees.Delete(t.Context(), w.bigJuniper.ID()))
		_, err = done.FindByID(t.Context(), looked.ID())
		require.NoError(t, err)
	})
	t.Run(`Given an open case of a juniper and an olive with reminders,
	when the olive leaves the case and the case is closed,
	then the olive leaves the case reminders, the empty ones are deleted and closing deletes the rest`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		cases := postgres.NewCaseRepository(w.pool, tracer())
		memos := postgres.NewMemoRepository(w.pool, tracer())
		free := health.Diagnosis{Kind: health.Abiotic, ProblemName: "Yellow tips", Certainty: health.Suspected}
		c := fixtures.CaseBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free,
			Trees: &[]health.CaseTree{{TreeID: w.bigJuniper.ID()}, {TreeID: w.olive1.ID()}},
		}.Build()
		require.NoError(t, cases.Add(t.Context(), c))
		both := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, CaseID: new(c.ID()), TreeIDs: new(sorted(w.bigJuniper.ID(), w.olive1.ID()))}.Build()
		olive := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, CaseID: new(c.ID()), TreeIDs: &[]uuid.UUID{w.olive1.ID()}}.Build()
		outside := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &[]uuid.UUID{w.olive1.ID()}}.Build()
		for _, m := range []*memo.Memo{both, olive, outside} {
			require.NoError(t, memos.Add(t.Context(), m))
		}
		ofCase, err := memos.FindByOwner(t.Context(), w.owner, uuid.Nil, c.ID())
		require.NoError(t, err)
		require.ElementsMatch(t, []uuid.UUID{both.ID(), olive.ID()}, memoIDs(ofCase))

		require.NoError(t, c.Update([]uuid.UUID{w.bigJuniper.ID()}, new(c.Data().Details), health.DateOf(fixtures.CreatedAt), fixtures.CreatedAt))
		require.NoError(t, cases.Update(t.Context(), c, nil))
		left, err := memos.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, left.TreeIDs())
		_, err = memos.FindByID(t.Context(), olive.ID())
		require.ErrorIs(t, err, memo.ErrNotFound)
		_, err = memos.FindByID(t.Context(), outside.ID())
		require.NoError(t, err)

		today := health.DateOf(fixtures.CreatedAt)
		require.NoError(t, c.Close(today, map[uuid.UUID]health.Result{w.bigJuniper.ID(): health.Improved}, health.Text{}, today, fixtures.CreatedAt))
		require.NoError(t, cases.Update(t.Context(), c, nil))
		_, err = memos.FindByID(t.Context(), both.ID())
		require.ErrorIs(t, err, memo.ErrNotFound)
		_, err = memos.FindByID(t.Context(), outside.ID())
		require.NoError(t, err)
	})
}

func TestMemosMigration(t *testing.T) {
	t.Parallel()
	t.Run(`Given a database before the reminders with a planned inspection of two trees, one already done, and a logged inspection,
	when the reminders migration runs,
	then they become a pending and a done reminder titled Inspecció and inspection is no longer a work kind`, func(t *testing.T) {
		t.Parallel()
		databaseURL := newDatabaseURL(t)
		runner, err := migrate.New("file://migrations", strings.Replace(databaseURL, "postgres://", "pgx5://", 1))
		require.NoError(t, err)
		defer func() { _, _ = runner.Close() }()
		require.NoError(t, runner.Migrate(20261226090000))
		pool, err := postgres.Connect(t.Context(), databaseURL)
		require.NoError(t, err)
		defer pool.Close()
		owner, _ := addUsersBefore(t, pool)
		all, err := postgres.NewSpeciesRepository(pool, tracer()).FindAll(t.Context())
		require.NoError(t, err)
		juniper := findByScientificName(t, all, "Juniperus sabina").ID()
		trees := postgres.NewTreeRepository(pool, tracer())
		big := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &juniper, Name: new("Savina gran")}.Build()
		small := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &juniper, Name: new("Savina petita")}.Build()
		require.NoError(t, trees.Add(t.Context(), big))
		require.NoError(t, trees.Add(t.Context(), small))
		planned, logged := uuid.New(), uuid.New()
		remindedAt := time.Date(2027, time.March, 1, 8, 0, 0, 0, time.UTC)
		_, err = pool.Exec(t.Context(), `INSERT INTO planned_works (id, owner_id, kind, due_on, notes, reminded_at, created_at, updated_at)
			VALUES ($1, $2, 'inspection', '2027-03-01', 'Yellow tips?', $3, $4, $4)`, planned, owner, remindedAt, fixtures.CreatedAt)
		require.NoError(t, err)
		_, err = pool.Exec(t.Context(), `INSERT INTO planned_work_trees (planned_work_id, tree_id, done) VALUES ($1, $2, false), ($1, $3, true)`,
			planned, big.ID(), small.ID())
		require.NoError(t, err)
		_, err = pool.Exec(t.Context(), `INSERT INTO tree_works (id, owner_id, tree_id, kind, done_on, notes, created_at, updated_at)
			VALUES ($1, $2, $3, 'inspection', '2026-11-15', 'Looks fine', $4, $4)`, logged, owner, small.ID(), fixtures.CreatedAt)
		require.NoError(t, err)

		require.NoError(t, runner.Up())

		pending, err := postgres.NewMemoRepository(pool, tracer()).FindByID(t.Context(), planned)
		require.NoError(t, err)
		require.Equal(t, "Inspecció", pending.Details().Title.String())
		require.Equal(t, "Yellow tips?", pending.Details().Notes.String())
		require.Equal(t, "once", pending.Repeat().Unit().String())
		require.Equal(t, "2027-03-01", pending.DueOn().String())
		require.Equal(t, []uuid.UUID{big.ID()}, pending.TreeIDs())
		require.True(t, remindedAt.Equal(pending.RemindedAt()))
		done, err := postgres.NewDoneMemoRepository(pool, tracer()).FindByID(t.Context(), logged)
		require.NoError(t, err)
		require.Equal(t, "Inspecció", done.Details().Title.String())
		require.Equal(t, "Looks fine", done.Details().Notes.String())
		require.Equal(t, "2026-11-15", done.DueOn().String())
		require.Equal(t, "2026-11-15", done.DoneOn().String())
		require.Equal(t, []uuid.UUID{small.ID()}, done.TreeIDs())
		require.Equal(t, uuid.Nil, done.MemoID())
		var works int
		require.NoError(t, pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM planned_works) + (SELECT count(*) FROM tree_works)").Scan(&works))
		require.Zero(t, works)
		_, err = pool.Exec(t.Context(), `INSERT INTO tree_works (id, owner_id, tree_id, kind, done_on, created_at, updated_at)
			VALUES ($1, $2, $3, 'inspection', '2026-11-15', now(), now())`, uuid.New(), owner, small.ID())
		require.ErrorContains(t, err, "tree_works_kind_known")
	})
}
