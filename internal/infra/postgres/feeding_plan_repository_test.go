//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestFeedingPlanRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given a feeding plan with a fertiliser bottle and a calcium bottle,
	when it is added, listed, updated, completed, its application deleted and the plan deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewFeedingPlanRepository(w.pool, tracer())
		applications := postgres.NewApplicationRepository(w.pool, tracer())
		later := fixtures.CreatedAt.AddDate(0, 5, 0)
		bottles := []care.FeedingBottle{
			{
				ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(w.soap.ID(), "8 ml"), fixtures.ProductDose(w.calcium.ID(), "5,4 g")},
				Weeks: []int{1, 3}, Notes: must(care.ParseNotes("Dissolve the salt first.")),
			},
			{ID: uuid.New(), Products: []care.ProductDose{fixtures.ProductDose(w.calcium.ID(), "43 ml")}, Weeks: []int{2}},
		}
		plan := fixtures.FeedingPlanBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, PrepDay: new(time.Saturday), Bottles: &bottles,
			PostponedTo: new("2027-01-04"),
		}.Build()
		foreign := fixtures.FeedingPlanBuilder{
			ID: new(uuid.New()), OwnerID: &w.other, Bottles: new([]care.FeedingBottle{}), Name: new("Other"),
		}.Build()
		require.NoError(t, repo.Add(t.Context(), plan))
		require.NoError(t, repo.Add(t.Context(), foreign))

		found, err := repo.FindByID(t.Context(), plan.ID())
		require.NoError(t, err)
		require.Equal(t, "Adob", found.Name().String())
		require.Equal(t, time.Saturday, found.PrepDay())
		require.Equal(t, "2026-12-28", found.StartOn().String())
		require.Equal(t, "2027-01-04", found.PostponedTo().String())
		require.False(t, found.Paused())
		require.InDelta(t, care.DefaultBottleMl, found.Dosing().BottleMl(), 1e-9)
		require.Equal(t, bottles, found.Bottles())
		listed, err := repo.FindByOwner(t.Context(), w.owner)
		require.NoError(t, err)
		require.Len(t, listed, 1)
		require.Equal(t, plan.ID(), listed[0].ID())

		require.NoError(t, plan.Skip(care.YearWeek{Year: 2027, Week: 2}, later))
		require.NoError(t, plan.Skip(care.YearWeek{Year: 2028, Week: 2}, later))
		details, err := plan.Details(care.YearWeek{Year: 2027, Week: 1}, must(care.ParseDate("2027-01-02")))
		require.NoError(t, err)
		a, err := care.New(uuid.New(), w.owner, &details, []uuid.UUID{w.juniper}, []uuid.UUID{w.bigJuniper.ID()}, later)
		require.NoError(t, err)
		require.NoError(t, plan.Do(care.YearWeek{Year: 2027, Week: 1}, a.ID(), later))
		require.NoError(t, repo.Complete(t.Context(), plan, a))
		found, err = repo.FindByID(t.Context(), plan.ID())
		require.NoError(t, err)
		require.Equal(t, []care.WeekMark{
			{YearWeek: care.YearWeek{Year: 2027, Week: 1}, State: care.WeekDone, ApplicationID: a.ID()},
			{YearWeek: care.YearWeek{Year: 2027, Week: 2}, State: care.WeekSkipped},
			{YearWeek: care.YearWeek{Year: 2028, Week: 2}, State: care.WeekSkipped},
		}, found.Marks())
		require.True(t, found.PostponedTo().IsZero())
		stored, err := applications.FindByID(t.Context(), a.ID())
		require.NoError(t, err)
		require.Equal(t, a.Details(), stored.Details())
		require.True(t, stored.Details().Dosing.IsBottle())

		require.NoError(t, applications.Delete(t.Context(), a.ID()))
		found, err = repo.FindByID(t.Context(), plan.ID())
		require.NoError(t, err)
		require.Len(t, found.Marks(), 2)
		current, ok := found.Current()
		require.True(t, ok)
		require.Equal(t, care.YearWeek{Year: 2027, Week: 1}, current.YearWeek)

		require.NoError(t, found.DeleteBottle(bottles[1].ID, later))
		require.NoError(t, found.Update(must(care.ParsePlanName("Adob 2028")), time.Monday, must(care.NewBottle(500)), later))
		found.SetPaused(true, later)
		require.NoError(t, repo.Update(t.Context(), found))
		found, err = repo.FindByID(t.Context(), plan.ID())
		require.NoError(t, err)
		require.Equal(t, "Adob 2028", found.Name().String())
		require.Len(t, found.Bottles(), 1)
		require.Equal(t, time.Monday, found.PrepDay())
		require.True(t, found.Paused())

		require.NoError(t, repo.Delete(t.Context(), plan.ID()))
		_, err = repo.FindByID(t.Context(), plan.ID())
		require.ErrorIs(t, err, care.ErrPlanNotFound)
		require.ErrorIs(t, repo.Delete(t.Context(), plan.ID()), care.ErrPlanNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), plan), care.ErrPlanNotFound)
	})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
