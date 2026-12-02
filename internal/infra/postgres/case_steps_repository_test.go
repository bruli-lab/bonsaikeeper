//go:build infra

package postgres_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCaseSteps(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case of a juniper and an olive with treatment steps,
	when a step is done, a tree leaves the case and the case is closed,
	then the application keeps the case, the steps follow the trees of the case and closing deletes them`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		cases := postgres.NewCaseRepository(w.pool, tracer())
		schedules := postgres.NewScheduleRepository(w.pool, tracer())
		applications := postgres.NewApplicationRepository(w.pool, tracer())
		free := health.Diagnosis{Kind: health.Pest, ProblemName: "Scale", Certainty: health.Confirmed}
		c := fixtures.CaseBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free,
			Trees: &[]health.CaseTree{{TreeID: w.bigJuniper.ID()}, {TreeID: w.olive1.ID()}},
		}.Build()
		require.NoError(t, cases.Add(t.Context(), c))
		both := fixtures.ScheduleBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.soap.ID()), CaseID: new(c.ID()),
			SpeciesIDs: &[]uuid.UUID{w.juniper, w.olive}, TreeIDs: &[]uuid.UUID{w.bigJuniper.ID(), w.olive1.ID()},
		}.Build()
		olive := fixtures.ScheduleBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.calcium.ID()), CaseID: new(c.ID()),
			SpeciesIDs: &[]uuid.UUID{w.olive}, TreeIDs: &[]uuid.UUID{w.olive1.ID()},
		}.Build()
		plain := fixtures.ScheduleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.calcium.ID()), SpeciesIDs: &[]uuid.UUID{w.olive}}.Build()
		require.NoError(t, schedules.Add(t.Context(), both))
		require.NoError(t, schedules.Add(t.Context(), olive))
		require.NoError(t, schedules.Add(t.Context(), plain))
		orphan := fixtures.ScheduleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, CaseID: new(uuid.New()), TreeIDs: &[]uuid.UUID{w.olive1.ID()}}.Build()
		require.ErrorIs(t, schedules.Add(t.Context(), orphan), care.ErrInvalidCase)
		lost := fixtures.ScheduleBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.soap.ID()), CaseID: new(c.ID()), SpeciesIDs: &[]uuid.UUID{w.olive}, TreeIDs: &[]uuid.UUID{uuid.New()},
		}.Build()
		require.ErrorIs(t, schedules.Add(t.Context(), lost), care.ErrInvalidTrees)

		found, err := schedules.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, c.ID(), found.CaseID())
		require.Equal(t, sorted(w.bigJuniper.ID(), w.olive1.ID()), found.TreeIDs())
		found, err = schedules.FindByID(t.Context(), plain.ID())
		require.NoError(t, err)
		require.False(t, found.IsStep())
		require.Nil(t, found.TreeIDs())

		a := w.application(t, w.owner, w.soap.ID(), "2026-12-01", []uuid.UUID{w.juniper}, []uuid.UUID{w.bigJuniper.ID()})
		a.LinkCase(c.ID())
		require.NoError(t, schedules.Complete(t.Context(), both, a, false))
		linked, err := applications.FindByOwner(t.Context(), w.owner, &app.ApplicationFilter{CaseID: c.ID()})
		require.NoError(t, err)
		require.Len(t, linked, 1)
		require.Equal(t, c.ID(), linked[0].CaseID())

		require.NoError(t, c.Update([]uuid.UUID{w.bigJuniper.ID()}, new(c.Data().Details), health.DateOf(fixtures.CreatedAt), fixtures.CreatedAt))
		require.NoError(t, cases.Update(t.Context(), c, nil))
		found, err = schedules.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, found.TreeIDs())
		require.Equal(t, []uuid.UUID{w.juniper}, found.SpeciesIDs())
		_, err = schedules.FindByID(t.Context(), olive.ID())
		require.ErrorIs(t, err, care.ErrScheduleNotFound)

		today := health.DateOf(fixtures.CreatedAt)
		require.NoError(t, c.Close(today, map[uuid.UUID]health.Result{w.bigJuniper.ID(): health.Cured}, health.Text{}, today, fixtures.CreatedAt))
		require.NoError(t, cases.Update(t.Context(), c, nil))
		_, err = schedules.FindByID(t.Context(), both.ID())
		require.ErrorIs(t, err, care.ErrScheduleNotFound)
		_, err = schedules.FindByID(t.Context(), plain.ID())
		require.NoError(t, err)

		require.NoError(t, cases.Delete(t.Context(), c.ID()))
		kept, err := applications.FindByID(t.Context(), a.ID())
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, kept.CaseID())
	})
}
