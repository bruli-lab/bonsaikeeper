//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func scheduleIDs(schedules []*care.Schedule) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(schedules))
	for _, s := range schedules {
		ids = append(ids, s.ID())
	}
	return ids
}

func TestScheduleRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given two products and two species,
	when schedules are added, listed, postponed, updated, completed and deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewScheduleRepository(w.pool, tracer())
		applications := postgres.NewApplicationRepository(w.pool, tracer())
		later := fixtures.CreatedAt.AddDate(1, 0, 0)
		monthly := fixtures.ScheduleBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.calcium.ID()), SpeciesIDs: new([]uuid.UUID{w.juniper, w.olive}),
			Repeat: new(fixtures.MustRepeat("month", 1)), StartOn: new("2026-01-31"), NextOn: new("2026-02-28"), PostponedTo: new("2026-03-02"), Postponements: new(2),
		}.Build()
		once := fixtures.ScheduleBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.soap.ID()), SpeciesIDs: new([]uuid.UUID{w.olive}),
			Repeat: new(fixtures.MustRepeat("once", 0)), NextOn: new("2026-02-01"), Paused: new(true),
		}.Build()
		foreign := fixtures.ScheduleBuilder{ID: new(uuid.New()), OwnerID: &w.other, ProductID: new(w.calcium.ID()), SpeciesIDs: new([]uuid.UUID{w.olive})}.Build()
		for _, s := range []*care.Schedule{monthly, once, foreign} {
			require.NoError(t, repo.Add(t.Context(), s))
		}

		found, err := repo.FindByID(t.Context(), monthly.ID())
		require.NoError(t, err)
		require.Equal(t, monthly.Plan(), found.Plan())
		require.Equal(t, monthly.Repeat(), found.Repeat())
		require.Equal(t, sorted(w.juniper, w.olive), found.SpeciesIDs())
		require.Equal(t, "2026-01-31", found.StartOn().String())
		require.Equal(t, "2026-02-28", found.NextOn().String())
		require.Equal(t, "2026-03-02", found.DueOn().String())
		require.Equal(t, 2, found.Postponements())
		require.False(t, found.Paused())
		require.True(t, monthly.CreatedAt().Equal(found.CreatedAt()))
		listed, err := repo.FindByOwner(t.Context(), w.owner)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{once.ID(), monthly.ID()}, scheduleIDs(listed))
		require.True(t, listed[0].Paused())
		require.True(t, listed[0].PostponedTo().IsZero())

		plan := monthly.Plan()
		plan.Products = []care.ProductDose{fixtures.ProductDose(w.soap.ID(), "1 g/L"), fixtures.ProductDose(w.calcium.ID(), "3 ml/L")}
		require.NoError(t, monthly.Update(&plan, []uuid.UUID{w.olive}, monthly.Repeat(), monthly.DueOn(), later))
		require.NoError(t, repo.Update(t.Context(), monthly))
		found, err = repo.FindByID(t.Context(), monthly.ID())
		require.NoError(t, err)
		require.Equal(t, plan.Products, found.Plan().Products)
		require.True(t, found.Plan().Dosing.IsZero())
		dosing, err := care.NewDosing(10, 60)
		require.NoError(t, err)
		plan.Method, plan.Dosing = care.Fertigation, dosing
		plan.Products = []care.ProductDose{fixtures.ProductDose(w.soap.ID(), "3 ml/L")}
		require.NoError(t, monthly.Update(&plan, []uuid.UUID{w.olive}, monthly.Repeat(), monthly.DueOn(), later))
		require.NoError(t, repo.Update(t.Context(), monthly))
		found, err = repo.FindByID(t.Context(), monthly.ID())
		require.NoError(t, err)
		require.Equal(t, plan, found.Plan())
		require.Equal(t, []uuid.UUID{w.olive}, found.SpeciesIDs())
		require.Equal(t, "2026-03-02", found.DueOn().String())

		done := w.application(t, w.owner, w.soap.ID(), "2026-03-02", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		finished, err := monthly.Do(care.DateOf(fixtures.CreatedAt.AddDate(0, 3, 0)), later)
		require.NoError(t, err)
		require.False(t, finished)
		require.NoError(t, repo.Complete(t.Context(), monthly, done, false))
		found, err = repo.FindByID(t.Context(), monthly.ID())
		require.NoError(t, err)
		require.Equal(t, monthly.NextOn(), found.NextOn())
		require.True(t, found.PostponedTo().IsZero())
		_, err = applications.FindByID(t.Context(), done.ID())
		require.NoError(t, err)

		last := w.application(t, w.owner, w.soap.ID(), "2026-02-01", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		require.NoError(t, repo.Complete(t.Context(), once, last, true))
		_, err = repo.FindByID(t.Context(), once.ID())
		require.ErrorIs(t, err, care.ErrScheduleNotFound)

		broken := w.application(t, w.owner, uuid.New(), "2026-02-01", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		require.ErrorIs(t, repo.Complete(t.Context(), monthly, broken, false), care.ErrInvalidProduct)
		_, err = applications.FindByID(t.Context(), broken.ID())
		require.ErrorIs(t, err, care.ErrNotFound)

		require.NoError(t, repo.Delete(t.Context(), monthly.ID()))
		require.ErrorIs(t, repo.Delete(t.Context(), monthly.ID()), care.ErrScheduleNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), monthly), care.ErrScheduleNotFound)
		require.ErrorIs(t, repo.Complete(t.Context(), monthly, w.application(t, w.owner, w.soap.ID(), "2026-02-01", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()}), true),
			care.ErrScheduleNotFound)
	})

	t.Run(`Given schedules of an owner with reminders and of an owner without them,
	when the reminder candidates are listed and one is marked,
	then only the due and active schedules of the owner with reminders are listed and the mark is kept`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewScheduleRepository(w.pool, tracer())
		users := postgres.NewUserRepository(w.pool, tracer())
		owner, err := users.FindByID(t.Context(), w.owner)
		require.NoError(t, err)
		owner.SetReminders(fixtures.MustReminders("bonsai-pau", "09:00", "ca"), fixtures.CreatedAt)
		require.NoError(t, users.Update(t.Context(), owner))
		build := func(ownerID uuid.UUID, nextOn string, paused bool) *care.Schedule {
			s := fixtures.ScheduleBuilder{
				ID: new(uuid.New()), OwnerID: &ownerID, ProductID: new(w.calcium.ID()), SpeciesIDs: new([]uuid.UUID{w.olive}),
				NextOn: &nextOn, Paused: &paused,
			}.Build()
			require.NoError(t, repo.Add(t.Context(), s))
			return s
		}
		late := build(w.owner, "2026-12-01", false)
		today := build(w.owner, "2026-12-05", false)
		build(w.owner, "2026-12-06", false)
		build(w.owner, "2026-12-01", true)
		build(w.other, "2026-12-01", false)
		now := time.Date(2026, time.December, 4, 23, 30, 0, 0, time.UTC)

		found, err := repo.FindReminderCandidates(t.Context(), now)

		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{late.ID(), today.ID()}, scheduleIDs(found))
		require.NoError(t, repo.MarkReminded(t.Context(), late.ID(), now))
		require.NoError(t, repo.Update(t.Context(), late))
		stored, err := repo.FindByID(t.Context(), late.ID())
		require.NoError(t, err)
		require.True(t, now.Equal(stored.RemindedAt()))
		require.ErrorIs(t, repo.MarkReminded(t.Context(), uuid.New(), now), care.ErrScheduleNotFound)
	})

	t.Run(`Given custom repetitions,
	when they are stored and read back,
	then the weekdays, the month mode, the end and the season are kept`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewScheduleRepository(w.pool, tracer())
		seasonEnd, err := care.ParseMonthDay("06-19")
		require.NoError(t, err)
		repeats := []*care.RepeatSpec{
			{Unit: "week", Every: 4, SeasonEnd: seasonEnd},
			{Unit: "month", Every: 1, SeasonEnd: seasonEnd},
			{Unit: "week", Every: 2, Weekdays: []time.Weekday{time.Monday, time.Thursday}, EndsOn: care.DateOf(time.Date(2027, time.June, 30, 0, 0, 0, 0, time.UTC))},
			{Unit: "month", Every: 1, MonthBy: "last_weekday", Count: 6},
			{Unit: "day", Every: 10},
		}
		for _, spec := range repeats {
			rep, err := care.NewRepeat(spec)
			require.NoError(t, err)
			s := fixtures.ScheduleBuilder{
				ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.calcium.ID()), SpeciesIDs: new([]uuid.UUID{w.olive}),
				Repeat: &rep, NextOn: new("2026-12-28"),
			}.Build()
			require.NoError(t, repo.Add(t.Context(), s))

			found, err := repo.FindByID(t.Context(), s.ID())

			require.NoError(t, err)
			require.Equal(t, rep, found.Repeat())
			require.NoError(t, repo.Update(t.Context(), found))
			found, err = repo.FindByID(t.Context(), s.ID())
			require.NoError(t, err)
			require.Equal(t, rep, found.Repeat())
		}
	})

	t.Run(`Given a schedule of a product and a species,
	when unknown references are stored or the product, the species or the owner are deleted,
	then it returns the domain errors and the owner takes the schedule away`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewScheduleRepository(w.pool, tracer())
		require.ErrorIs(t, repo.Add(t.Context(), fixtures.ScheduleBuilder{
			ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(uuid.New()), SpeciesIDs: new([]uuid.UUID{w.juniper}),
		}.Build()), care.ErrInvalidProduct)
		require.ErrorIs(t, repo.Add(t.Context(), fixtures.ScheduleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.soap.ID())}.Build()), care.ErrInvalidSpecies)
		s := fixtures.ScheduleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.soap.ID()), SpeciesIDs: new([]uuid.UUID{w.juniper})}.Build()
		require.NoError(t, repo.Add(t.Context(), s))

		require.ErrorIs(t, postgres.NewProductRepository(w.pool, tracer()).Delete(t.Context(), w.soap.ID()), product.ErrInUse)
		require.ErrorIs(t, postgres.NewSpeciesRepository(w.pool, tracer()).Delete(t.Context(), w.juniper), species.ErrInUse)

		_, err := w.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", w.owner)
		require.NoError(t, err)
		_, err = repo.FindByID(t.Context(), s.ID())
		require.ErrorIs(t, err, care.ErrScheduleNotFound)
	})
}
