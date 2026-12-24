//go:build infra

package postgres_test

import (
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestRuleRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given two users,
	when rules are added, read, updated and deleted,
	then each user has their own and the products and species in a rule cannot be deleted`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		rules := postgres.NewRuleRepository(w.pool, tracer())
		doses := []care.ProductDose{fixtures.ProductDose(w.soap.ID(), "2 ml/L"), fixtures.ProductDose(w.calcium.ID(), "")}
		species1 := sorted(w.juniper, w.olive)
		pruning := fixtures.RuleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Details: fixtures.RuleDetailsBuilder{
			SpeciesIDs: &species1, Months: &[]int{3, 11}, Products: &doses,
		}}.Build()
		shade := fixtures.RuleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Details: fixtures.RuleDetailsBuilder{
			Trigger: new(rule.Heat), AllSpecies: new(true), SpeciesIDs: &[]uuid.UUID{}, Months: &[]int{}, Products: &[]care.ProductDose{}, Method: new(product.Method("")),
		}}.Build()
		require.NoError(t, rules.Add(t.Context(), pruning))
		require.NoError(t, rules.Add(t.Context(), shade))

		found, err := rules.FindByID(t.Context(), pruning.ID())
		require.NoError(t, err)
		require.Equal(t, pruning.Details(), found.Details())
		require.True(t, found.OwnedBy(w.owner))
		mine, err := rules.FindByOwner(t.Context(), w.owner)
		require.NoError(t, err)
		require.Len(t, mine, 2)
		theirs, err := rules.FindByOwner(t.Context(), w.other)
		require.NoError(t, err)
		require.Empty(t, theirs)

		lostProduct := []care.ProductDose{fixtures.ProductDose(uuid.New(), "")}
		require.ErrorIs(t, rules.Add(t.Context(), fixtures.RuleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Details: fixtures.RuleDetailsBuilder{
			SpeciesIDs: &species1, Products: &lostProduct,
		}}.Build()), care.ErrInvalidProduct)
		require.ErrorIs(t, rules.Add(t.Context(), fixtures.RuleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Details: fixtures.RuleDetailsBuilder{
			SpeciesIDs: &[]uuid.UUID{uuid.New()}, Products: &doses,
		}}.Build()), care.ErrInvalidSpecies)

		products, catalog := postgres.NewProductRepository(w.pool, tracer()), postgres.NewSpeciesRepository(w.pool, tracer())
		unused := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("Testus ruleus")}.Build()
		require.NoError(t, catalog.Add(t.Context(), unused))
		details := pruning.Details()
		details.SpeciesIDs = []uuid.UUID{unused.ID()}
		details.Products = doses[:1]
		require.NoError(t, pruning.Update(&details, fixtures.CreatedAt))
		require.NoError(t, rules.Update(t.Context(), pruning))
		found, err = rules.FindByID(t.Context(), pruning.ID())
		require.NoError(t, err)
		require.Equal(t, pruning.Details(), found.Details())
		require.ErrorIs(t, products.Delete(t.Context(), w.soap.ID()), product.ErrInUse)
		require.ErrorIs(t, catalog.Delete(t.Context(), unused.ID()), species.ErrInUse)

		require.NoError(t, rules.Delete(t.Context(), pruning.ID()))
		_, err = rules.FindByID(t.Context(), pruning.ID())
		require.ErrorIs(t, err, rule.ErrNotFound)
		require.ErrorIs(t, rules.Delete(t.Context(), pruning.ID()), rule.ErrNotFound)
		require.ErrorIs(t, rules.Update(t.Context(), pruning), rule.ErrNotFound)
		require.NoError(t, products.Delete(t.Context(), w.soap.ID()))
		require.NoError(t, catalog.Delete(t.Context(), unused.ID()))
	})
	t.Run(`Given a user with a rule using their own product,
	when the user is deleted,
	then the rule goes away with them`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		doses := []care.ProductDose{fixtures.ProductDose(w.soap.ID(), "")}
		require.NoError(t, postgres.NewRuleRepository(w.pool, tracer()).Add(t.Context(), fixtures.RuleBuilder{
			OwnerID: &w.owner, Details: fixtures.RuleDetailsBuilder{SpeciesIDs: &[]uuid.UUID{w.olive}, Products: &doses},
		}.Build()))

		_, err := w.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", w.owner)

		require.NoError(t, err)
		require.Zero(t, countRows(t, w.pool, "care_rules"))
	})
}

func TestRuleRepository_References(t *testing.T) {
	t.Parallel()
	t.Run(`Given a disease rule that replaces a product,
	when it is saved and its product and problem are deleted,
	then it keeps both and they are in use until the rule goes`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		rules, products := postgres.NewRuleRepository(w.pool, tracer()), postgres.NewProductRepository(w.pool, tracer())
		problems := postgres.NewProblemRepository(w.pool, tracer())
		problem := fixtures.ProblemBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Catalan: new("Prova de regla"), English: new("Rule test")}.Build()
		require.NoError(t, problems.Add(t.Context(), problem))
		disease := fixtures.RuleBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Details: fixtures.RuleDetailsBuilder{
			Trigger: new(rule.Disease), SpeciesIDs: &[]uuid.UUID{w.olive}, Products: &[]care.ProductDose{fixtures.ProductDose(w.calcium.ID(), "")},
			ReplacesID: new(w.soap.ID()), ProblemID: new(problem.ID()),
		}}.Build()

		require.NoError(t, rules.Add(t.Context(), disease))

		found, err := rules.FindByID(t.Context(), disease.ID())
		require.NoError(t, err)
		require.Equal(t, disease.Details(), found.Details())
		require.ErrorIs(t, products.Delete(t.Context(), w.soap.ID()), product.ErrInUse)
		require.ErrorIs(t, problems.Delete(t.Context(), problem.ID()), health.ErrProblemInUse)
		details := disease.Details()
		details.ProblemID = uuid.New()
		require.NoError(t, disease.Update(&details, fixtures.CreatedAt))
		require.ErrorIs(t, rules.Update(t.Context(), disease), health.ErrProblemNotFound)
		details.ProblemID, details.ReplacesID = uuid.Nil, uuid.New()
		require.NoError(t, disease.Update(&details, fixtures.CreatedAt))
		require.ErrorIs(t, rules.Update(t.Context(), disease), care.ErrInvalidProduct)
		require.NoError(t, rules.Delete(t.Context(), disease.ID()))
		require.NoError(t, products.Delete(t.Context(), w.soap.ID()))
		require.NoError(t, problems.Delete(t.Context(), problem.ID()))
	})
	t.Run(`Given two schedules and an application that replaces them,
	when it is added with both skipped,
	then one moves, the finished one goes and nothing changes when one of them is gone`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		schedules, applications := postgres.NewScheduleRepository(w.pool, tracer()), postgres.NewApplicationRepository(w.pool, tracer())
		plan := func(repeat care.Repeat) *care.Schedule {
			s := fixtures.ScheduleBuilder{
				ID: new(uuid.New()), OwnerID: &w.owner, ProductID: new(w.soap.ID()), SpeciesIDs: &[]uuid.UUID{w.olive}, Repeat: &repeat,
			}.Build()
			require.NoError(t, schedules.Add(t.Context(), s))
			return s
		}
		weekly, once := plan(fixtures.MustRepeat("week", 1)), plan(fixtures.MustRepeat("once", 0))
		skip := func(s *care.Schedule) app.SkippedSchedule {
			finished, err := s.Skip(s.DueOn(), fixtures.CreatedAt)
			require.NoError(t, err)
			return app.SkippedSchedule{Schedule: s, Finished: finished}
		}
		first := w.application(t, w.owner, w.calcium.ID(), "2026-12-04", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		second := w.application(t, w.owner, w.calcium.ID(), "2026-12-04", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})

		require.NoError(t, applications.Add(t.Context(), first, skip(weekly), skip(once)))
		require.ErrorIs(t, applications.Add(t.Context(), second, skip(weekly), app.SkippedSchedule{Schedule: once, Finished: true}), care.ErrScheduleNotFound)

		_, err := applications.FindByID(t.Context(), first.ID())
		require.NoError(t, err)
		_, err = applications.FindByID(t.Context(), second.ID())
		require.ErrorIs(t, err, care.ErrNotFound)
		found, err := schedules.FindByID(t.Context(), weekly.ID())
		require.NoError(t, err)
		require.Equal(t, "2026-12-12", found.DueOn().String())
		_, err = schedules.FindByID(t.Context(), once.ID())
		require.ErrorIs(t, err, care.ErrScheduleNotFound)
	})
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var count int
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&count))
	return count
}

func TestRulesMigration(t *testing.T) {
	t.Parallel()
	const before, after = 20261231130000, 20261231150000
	start := func(t *testing.T) (*migrate.Migrate, *pgxpool.Pool) {
		t.Helper()
		databaseURL := newDatabaseURL(t)
		runner, err := migrate.New("file://migrations", strings.Replace(databaseURL, "postgres://", "pgx5://", 1))
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = runner.Close() })
		require.NoError(t, runner.Migrate(before))
		pool, err := postgres.Connect(t.Context(), databaseURL)
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		return runner, pool
	}

	t.Run(`Given a database with an admin and a member and the Duaxo renamed,
	when the rules migration runs and is undone,
	then the admin gets the nine rules, the missing product is written in the notes and undoing it leaves nothing`, func(t *testing.T) {
		t.Parallel()
		runner, pool := start(t)
		admin, member := addUsersBefore(t, pool)
		_, err := pool.Exec(t.Context(), "UPDATE products SET name = 'Difenoconazol' WHERE name = 'Duaxo'")
		require.NoError(t, err)

		require.NoError(t, runner.Migrate(after))

		repo := postgres.NewRuleRepository(pool, tracer())
		rules, err := repo.FindByOwner(t.Context(), admin)
		require.NoError(t, err)
		require.Len(t, rules, 9)
		theirs, err := repo.FindByOwner(t.Context(), member)
		require.NoError(t, err)
		require.Empty(t, theirs)
		byTitle := map[string]rule.Details{}
		for _, r := range rules {
			d := r.Details()
			byTitle[d.Title.String()] = d
			require.True(t, d.AllSpecies || len(d.SpeciesIDs) > 0, d.Title.String())
		}
		pruning := byTitle["Després de podar l'ullastre"]
		require.Len(t, pruning.SpeciesIDs, 2)
		require.Len(t, pruning.Products, 2)
		require.Equal(t, "3 ml/L", pruning.Products[0].Dose.String())
		require.Equal(t, []int{3}, pruning.Months.List())
		mildew := byTitle["Oïdi als Quercus"]
		require.Empty(t, mildew.Products)
		require.Empty(t, mildew.Method)
		require.Equal(t, "Duaxo 5 ml/L", mildew.Notes.String())
		heat := byTitle["Més de 30 °C un dia de Sulfatodyo"]
		require.Len(t, heat.Products, 1)
		require.NotEqual(t, uuid.Nil, heat.ReplacesID)
		require.NotEqual(t, heat.Products[0].ProductID, heat.ReplacesID)
		require.NotEqual(t, uuid.Nil, mildew.ProblemID)
		require.Equal(t, uuid.Nil, pruning.ReplacesID)
		require.Equal(t, "5 g/L", heat.Products[0].Dose.String())

		require.NoError(t, runner.Migrate(before))
		require.Equal(t, seededProducts-1, countRows(t, pool, "products"))
		require.NoError(t, runner.Migrate(after))
		require.Equal(t, 9, countRows(t, pool, "care_rules"))
	})
	t.Run(`Given a database without users,
	when the rules migration runs,
	then it only adds the bicarbonate`, func(t *testing.T) {
		t.Parallel()
		runner, pool := start(t)

		require.NoError(t, runner.Migrate(after))

		require.Zero(t, countRows(t, pool, "care_rules"))
		require.Equal(t, seededProducts, countRows(t, pool, "products"))
	})
}
