//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAlertRepository_Facts(t *testing.T) {
	t.Parallel()
	t.Run(`Given due and future tasks and reminders, wirings, an open case and the trees of an owner, and a schedule of someone else,
	when the alert facts are read,
	then only the owner's due tasks, open wirings, open cases and active trees come back with their names and dates`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		schedules := postgres.NewScheduleRepository(w.pool, tracer())
		works := postgres.NewWorkRepository(w.pool, tracer())
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		cases := postgres.NewCaseRepository(w.pool, tracer())
		schedule := func(ownerID uuid.UUID, nextOn string, paused bool) *care.Schedule {
			s := fixtures.ScheduleBuilder{
				ID: new(uuid.New()), OwnerID: &ownerID, ProductID: new(w.calcium.ID()), SpeciesIDs: new([]uuid.UUID{w.olive}), NextOn: &nextOn, Paused: &paused,
			}.Build()
			require.NoError(t, schedules.Add(t.Context(), s))
			return s
		}
		due := schedule(w.owner, "2026-12-01", false)
		schedule(w.owner, "2026-12-05", false)
		schedule(w.owner, "2026-12-01", true)
		schedule(w.other, "2026-12-01", false)
		pinching := fixtures.PlannedWorkBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: new(sorted(w.bigJuniper.ID(), w.olive1.ID())), Kind: new(work.Pinching), DueOn: new("2026-12-04"),
		}.Build()
		require.NoError(t, planned.Add(t.Context(), pinching))
		memos := postgres.NewMemoRepository(w.pool, tracer())
		look := fixtures.MemoBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Title: new("Look at the roots"), TreeIDs: new([]uuid.UUID{w.olive1.ID()}), StartOn: new("2026-12-02"),
		}.Build()
		for _, m := range []*memo.Memo{
			look,
			fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, StartOn: new("2026-12-05")}.Build(),
			fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.other, StartOn: new("2026-12-01")}.Build(),
		} {
			require.NoError(t, memos.Add(t.Context(), m))
		}
		logWork := func(treeID uuid.UUID, kind work.Kind, on string) {
			require.NoError(t, works.Add(t.Context(), fixtures.WorkBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: &treeID, Kind: &kind, DoneOn: &on}.Build()))
		}
		logWork(w.bigJuniper.ID(), work.WiringOn, "2026-08-01")
		logWork(w.olive1.ID(), work.WiringOn, "2026-08-01")
		logWork(w.olive1.ID(), work.WiringOff, "2026-09-01")
		free := health.Diagnosis{Kind: health.Abiotic, ProblemName: "Yellow tips", Certainty: health.Suspected}
		open := fixtures.CaseBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free, NoticedOn: new("2026-11-01"), Trees: &[]health.CaseTree{{TreeID: w.bigJuniper.ID()}},
		}.Build()
		require.NoError(t, cases.Add(t.Context(), open))
		today, err := care.ParseDate("2026-12-04")
		require.NoError(t, err)

		facts, err := postgres.NewAlertRepository(w.pool, tracer()).Facts(t.Context(), w.owner, today, "ca")

		require.NoError(t, err)
		require.Len(t, facts.Tasks, 3)
		require.Equal(t, alert.Task{ID: due.ID(), Label: "Calci", Trees: "Ullastre", DueOn: date(t, "2026-12-01")}, facts.Tasks[0])
		require.Equal(t, alert.Task{ID: pinching.ID(), Work: true, Label: "pinching", Trees: "Savina gran, Ullastre", DueOn: today}, facts.Tasks[1])
		require.Equal(t, alert.Task{ID: look.ID(), Memo: true, Label: "Look at the roots", Trees: "Ullastre", DueOn: date(t, "2026-12-02")}, facts.Tasks[2])
		require.Equal(t, []alert.Wiring{{TreeID: w.bigJuniper.ID(), Tree: "Savina gran", On: date(t, "2026-08-01")}}, facts.Wirings)
		require.Equal(t, []alert.OpenCase{{ID: open.ID(), Name: "Yellow tips", Trees: "Savina gran", LastNews: date(t, "2026-11-01")}}, facts.Cases)
		require.Len(t, facts.Trees, 2)
		for _, tree := range facts.Trees {
			require.Equal(t, care.DateOf(fixtures.CreatedAt.In(time.UTC)), tree.Since)
			require.True(t, tree.LastPhoto.IsZero())
			if tree.ID == w.olive1.ID() {
				require.Equal(t, date(t, "2026-09-01"), tree.LastCare)
			}
		}
	})
}

func TestAlertRepository_PostponedTasks(t *testing.T) {
	t.Parallel()
	t.Run(`Given tasks for next week, some of them postponed, and a paused one,
	when the alert facts are read,
	then the postponed ones come back with their postponements and the others do not`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		schedules := postgres.NewScheduleRepository(w.pool, tracer())
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		memos := postgres.NewMemoRepository(w.pool, tracer())
		addSchedule := func(postponements int, paused bool) uuid.UUID {
			s := fixtures.ScheduleBuilder{
				ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.calcium.ID()), SpeciesIDs: new([]uuid.UUID{w.olive}), NextOn: new("2026-12-11"),
				Postponements: &postponements, Paused: &paused,
			}.Build()
			require.NoError(t, schedules.Add(t.Context(), s))
			return s.ID()
		}
		addPlanned := func(postponements int) uuid.UUID {
			p := fixtures.PlannedWorkBuilder{
				ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.olive1.ID()), DueOn: new("2026-12-11"), Postponements: &postponements,
			}.Build()
			require.NoError(t, planned.Add(t.Context(), p))
			return p.ID()
		}
		addMemo := func(postponements int) uuid.UUID {
			m := fixtures.MemoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, StartOn: new("2026-12-11"), Postponements: &postponements}.Build()
			require.NoError(t, memos.Add(t.Context(), m))
			return m.ID()
		}
		addSchedule(0, false)
		addSchedule(3, true)
		addPlanned(0)
		addMemo(0)
		expected := map[uuid.UUID]int{addSchedule(3, false): 3, addPlanned(4): 4, addMemo(5): 5}

		facts, err := postgres.NewAlertRepository(w.pool, tracer()).Facts(t.Context(), w.owner, date(t, "2026-12-04"), "ca")

		require.NoError(t, err)
		found := make(map[uuid.UUID]int, len(facts.Tasks))
		for _, task := range facts.Tasks {
			require.Equal(t, "2026-12-11", task.DueOn.String())
			found[task.ID] = task.Postponements
		}
		require.Equal(t, expected, found)
	})
}

func date(t *testing.T, value string) care.Date {
	t.Helper()
	d, err := care.ParseDate(value)
	require.NoError(t, err)
	return d
}

func TestDismissedAlertRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given an owner who dismisses alerts,
	when they are added twice, listed, restored and pruned,
	then the list follows and another owner sees none of them`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewDismissedAlertRepository(w.pool, tracer())
		at := time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC)
		for _, fp := range []string{"wire_on:a:2026-08-01", "task_due:b:2026-12-01", "task_due:b:2026-12-01", "tree_no_photo:c:2026-01-01"} {
			require.NoError(t, repo.Add(t.Context(), w.owner, fp, at))
		}

		found, err := repo.FindByOwner(t.Context(), w.owner)
		require.NoError(t, err)
		require.Equal(t, []string{"task_due:b:2026-12-01", "tree_no_photo:c:2026-01-01", "wire_on:a:2026-08-01"}, found)
		require.NoError(t, repo.Delete(t.Context(), w.owner, "tree_no_photo:c:2026-01-01"))
		require.NoError(t, repo.Prune(t.Context(), w.owner, []string{"wire_on:a:2026-08-01", "case_idle:d:2026-11-01"}))
		found, err = repo.FindByOwner(t.Context(), w.owner)
		require.NoError(t, err)
		require.Equal(t, []string{"wire_on:a:2026-08-01"}, found)
		others, err := repo.FindByOwner(t.Context(), w.other)
		require.NoError(t, err)
		require.Empty(t, others)
	})
}
