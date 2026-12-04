//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWorkTemplateRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given the migrations,
	when the work templates are listed,
	then they have the starting set in both languages`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)

		all, err := postgres.NewWorkTemplateRepository(w.pool, tracer()).FindAll(t.Context())

		require.NoError(t, err)
		require.Len(t, all, 13)
		matches := map[string]int{}
		for _, tmpl := range all {
			d := tmpl.Data()
			require.NotEmpty(t, d.NameEn)
			require.NotEmpty(t, d.DescriptionCa)
			require.NotEmpty(t, d.DescriptionEn)
			for _, name := range []string{"Pinus thunbergii 'Kotobuki'", "Pinus sylvestris", "Juniperus sabina", "Quercus ilex", "Olea europaea"} {
				if tmpl.Matches(name) {
					matches[name]++
				}
			}
		}
		require.Equal(t, map[string]int{"Pinus thunbergii 'Kotobuki'": 3, "Pinus sylvestris": 2, "Juniperus sabina": 1, "Quercus ilex": 3}, matches)
		mekiri := all[slicesIndex(all, "Mekiri")].Data()
		require.Equal(t, work.CandleRemoval, mekiri.Kind)
		require.Equal(t, work.MonthDay{Month: time.June, Day: 15}, mekiri.From)
		require.Equal(t, work.MonthDay{Month: time.July, Day: 15}, mekiri.To)
	})

	t.Run(`Given a yearly plan from a template for a juniper and an olive,
	when the juniper is done and then the olive,
	then the juniper stays in the plan as done until the plan moves to next year with both pending`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		planned := postgres.NewPlannedWorkRepository(w.pool, tracer())
		templates, err := postgres.NewWorkTemplateRepository(w.pool, tracer()).FindAll(t.Context())
		require.NoError(t, err)
		both := sorted(w.bigJuniper.ID(), w.olive1.ID())
		templateID := templates[0].ID()
		plan := fixtures.PlannedWorkBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, TreeIDs: &both, DueOn: new("2026-11-15"), Yearly: new("2026-11-15"), TemplateID: &templateID,
		}.Build()
		require.NoError(t, planned.Add(t.Context(), plan))
		doneOn := fixtures.WorkDetailsBuilder{On: new("2026-12-01")}.Build().On

		done, err := plan.Do([]uuid.UUID{w.bigJuniper.ID()}, uuid.New, doneOn, doneOn, fixtures.CreatedAt)
		require.NoError(t, err)
		require.NoError(t, planned.Complete(t.Context(), plan, done))

		found, err := planned.FindByID(t.Context(), plan.ID())
		require.NoError(t, err)
		require.Equal(t, both, found.TreeIDs())
		require.Equal(t, []uuid.UUID{w.bigJuniper.ID()}, found.DoneTreeIDs())
		require.Equal(t, "2026-11-15", found.Yearly().String())
		require.Equal(t, templateID, found.TemplateID())
		juniper, err := planned.FindByOwner(t.Context(), w.owner, w.bigJuniper.ID())
		require.NoError(t, err)
		require.Empty(t, juniper)
		olive, err := planned.FindByOwner(t.Context(), w.owner, w.olive1.ID())
		require.NoError(t, err)
		require.Len(t, olive, 1)

		rest, err := found.Do(nil, uuid.New, doneOn, doneOn, fixtures.CreatedAt)
		require.NoError(t, err)
		require.NoError(t, planned.Complete(t.Context(), found, rest))

		next, err := planned.FindByID(t.Context(), plan.ID())
		require.NoError(t, err)
		require.Equal(t, both, next.PendingTreeIDs())
		require.Empty(t, next.DoneTreeIDs())
		require.Equal(t, "2027-11-15", next.DueOn().String())
		require.Equal(t, "2027-11-15", next.Yearly().String())
		juniper, err = planned.FindByOwner(t.Context(), w.owner, w.bigJuniper.ID())
		require.NoError(t, err)
		require.Len(t, juniper, 1)
	})
}

func slicesIndex(all []*work.Template, name string) int {
	for i, tmpl := range all {
		if tmpl.Data().NameCa == name {
			return i
		}
	}
	return -1
}
