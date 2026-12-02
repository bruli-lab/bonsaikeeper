//go:build infra

package postgres_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func caseIDs(cases []*health.Case) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(cases))
	for _, c := range cases {
		ids = append(ids, c.ID())
	}
	return ids
}

func TestProblemRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given the seeded catalogue,
	when private problems are added, listed, updated and deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		owner, other := addUsers(t, pool)
		repo := postgres.NewProblemRepository(pool, tracer())

		seeded, err := repo.FindVisible(t.Context(), owner)
		require.NoError(t, err)
		require.Len(t, seeded, 27)
		require.Equal(t, "Antracnosi", seeded[0].Details().Names.Catalan.String())
		require.Equal(t, "Anthracnose", seeded[0].Details().Names.English.String())
		require.Equal(t, health.Fungus, seeded[0].Details().Kind)
		require.True(t, seeded[0].IsCatalog())
		require.NotEmpty(t, seeded[0].Details().Advice.Catalan.String())

		mine := fixtures.ProblemBuilder{ID: new(uuid.New()), OwnerID: &owner, Catalan: new("Trips"), English: new("Thrips"), Kind: new(health.Pest)}.Build()
		require.NoError(t, repo.Add(t.Context(), mine))
		require.ErrorIs(t, repo.Add(t.Context(), fixtures.ProblemBuilder{ID: new(uuid.New()), OwnerID: &owner, Catalan: new("trips")}.Build()),
			health.ErrProblemNameInUse)
		visible, err := repo.FindVisible(t.Context(), owner)
		require.NoError(t, err)
		require.Len(t, visible, 28)
		foreign, err := repo.FindVisible(t.Context(), other)
		require.NoError(t, err)
		require.Len(t, foreign, 27)

		details := mine.Details()
		details.Kind = health.Fungus
		require.NoError(t, mine.Update(&details, fixtures.CreatedAt.AddDate(0, 1, 0)))
		require.NoError(t, repo.Update(t.Context(), mine))
		found, err := repo.FindByID(t.Context(), mine.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())
		require.Equal(t, owner, found.OwnerID())

		require.NoError(t, repo.Delete(t.Context(), mine.ID()))
		_, err = repo.FindByID(t.Context(), mine.ID())
		require.ErrorIs(t, err, health.ErrProblemNotFound)
		require.ErrorIs(t, repo.Delete(t.Context(), mine.ID()), health.ErrProblemNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), mine), health.ErrProblemNotFound)
	})
}

func TestCaseRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given trees and a catalogue problem,
	when cases and follow-ups are added, listed, updated, closed and deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewCaseRepository(w.pool, tracer())
		problems := postgres.NewProblemRepository(w.pool, tracer())
		catalogue, err := problems.FindVisible(t.Context(), w.owner)
		require.NoError(t, err)
		mildew := catalogue[0].ID()
		diagnosis := health.Diagnosis{Kind: health.Pest, ProblemID: mildew, Certainty: health.Suspected}
		open := fixtures.CaseBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &diagnosis, Parts: new([]string{"leaves", "roots"}),
			Trees: &[]health.CaseTree{{TreeID: w.olive1.ID()}, {TreeID: w.bigJuniper.ID()}},
		}.Build()
		free := health.Diagnosis{Kind: health.Abiotic, ProblemName: "Hail", Certainty: health.Confirmed}
		closed := fixtures.CaseBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free, NoticedOn: new("2026-06-01"), ClosedOn: new("2026-07-01"),
			Trees: &[]health.CaseTree{{TreeID: w.olive1.ID(), Result: health.Improved}}, Lessons: new("Copper after the hail."),
		}.Build()
		require.NoError(t, repo.Add(t.Context(), closed))
		require.NoError(t, repo.Add(t.Context(), open))
		missing := fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free, Trees: &[]health.CaseTree{{TreeID: uuid.New()}}}.Build()
		require.ErrorIs(t, repo.Add(t.Context(), missing), health.ErrInvalidTrees)

		found, err := repo.FindByID(t.Context(), open.ID())
		require.NoError(t, err)
		require.Equal(t, open.Data().Details, found.Data().Details)
		require.Equal(t, []uuid.UUID{w.olive1.ID(), w.bigJuniper.ID()}, found.TreeIDs())
		require.Equal(t, diagnosis, found.Diagnosis())
		found, err = repo.FindByID(t.Context(), closed.ID())
		require.NoError(t, err)
		require.Equal(t, closed.Data().Trees, found.Data().Trees)
		require.Equal(t, "2026-07-01", found.Data().ClosedOn.String())
		require.Equal(t, free, found.Diagnosis())
		require.Equal(t, "Copper after the hail.", found.Data().Lessons.String())
		_, err = repo.FindByID(t.Context(), uuid.New())
		require.ErrorIs(t, err, health.ErrCaseNotFound)

		listed, err := repo.FindByOwner(t.Context(), w.owner, uuid.Nil)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{open.ID(), closed.ID()}, caseIDs(listed))
		listed, err = repo.FindByOwner(t.Context(), w.owner, w.bigJuniper.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{open.ID()}, caseIDs(listed))
		listed, err = repo.FindByOwner(t.Context(), w.other, uuid.Nil)
		require.NoError(t, err)
		require.Empty(t, listed)

		later := fixtures.CreatedAt.AddDate(1, 0, 0)
		today := health.DateOf(later)
		confirmed := health.Diagnosis{Kind: health.Pest, ProblemID: mildew, Certainty: health.Confirmed}
		changed, err := open.Diagnose(confirmed, later)
		require.NoError(t, err)
		require.True(t, changed)
		note, err := health.NewDiagnosisObservation(uuid.New(), open, today, today, later)
		require.NoError(t, err)
		require.NoError(t, repo.Update(t.Context(), open, note))
		notes, err := health.ParseText("Fewer spots.", health.MaxNotesLength, health.ErrInvalidNotes)
		require.NoError(t, err)
		better, err := health.NewObservation(uuid.New(), open, open.NoticedOn(), health.Better, notes, today, later)
		require.NoError(t, err)
		require.NoError(t, repo.AddObservation(t.Context(), better))
		observations, err := repo.FindObservations(t.Context(), open.ID())
		require.NoError(t, err)
		require.Len(t, observations, 2)
		require.Equal(t, better.ID(), observations[0].ID())
		require.Equal(t, health.Better, observations[0].Data().Trend)
		require.Equal(t, "Fewer spots.", observations[0].Data().Notes.String())
		require.True(t, observations[1].IsDiagnosis())
		require.Equal(t, confirmed, observations[1].Data().Diagnosis)
		one, err := repo.FindObservation(t.Context(), better.ID())
		require.NoError(t, err)
		require.Equal(t, open.ID(), one.CaseID())

		results := map[uuid.UUID]health.Result{w.olive1.ID(): health.Cured, w.bigJuniper.ID(): health.NoEffect}
		require.NoError(t, open.Close(today, results, notes, today, later))
		require.NoError(t, repo.Update(t.Context(), open, nil))
		found, err = repo.FindByID(t.Context(), open.ID())
		require.NoError(t, err)
		require.False(t, found.IsOpen())
		require.Equal(t, []health.CaseTree{{TreeID: w.olive1.ID(), Result: health.Cured}, {TreeID: w.bigJuniper.ID(), Result: health.NoEffect}}, found.Data().Trees)
		require.ErrorIs(t, problems.Delete(t.Context(), mildew), health.ErrProblemInUse)

		photos := postgres.NewPhotoRepository(w.pool, tracer())
		p := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: new(w.olive1.ID()), CaseID: new(open.ID())}.Build()
		require.NoError(t, photos.Add(t.Context(), p))
		inCase, err := photos.FindByCase(t.Context(), open.ID())
		require.NoError(t, err)
		require.Len(t, inCase, 1)
		require.Equal(t, open.ID(), inCase[0].CaseID())

		require.NoError(t, repo.DeleteObservation(t.Context(), better.ID()))
		require.ErrorIs(t, repo.DeleteObservation(t.Context(), better.ID()), health.ErrObservationNotFound)
		_, err = repo.FindObservation(t.Context(), better.ID())
		require.ErrorIs(t, err, health.ErrObservationNotFound)
		require.NoError(t, repo.Delete(t.Context(), open.ID()))
		require.ErrorIs(t, repo.Delete(t.Context(), open.ID()), health.ErrCaseNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), open, nil), health.ErrCaseNotFound)
		kept, err := photos.FindByID(t.Context(), p.ID())
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, kept.CaseID())
	})
}
