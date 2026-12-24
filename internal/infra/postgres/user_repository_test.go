//go:build infra

package postgres_test

import (
	"sync"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUserRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given an empty users table,
	when a user is added, found, updated and counted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		repo := postgres.NewUserRepository(newPool(t), tracer())
		u := fixtures.UserBuilder{}.Build()

		require.NoError(t, repo.AddFirst(t.Context(), u))
		count, err := repo.Count(t.Context())
		require.NoError(t, err)
		require.Equal(t, 1, count)

		byEmail, err := repo.FindByEmail(t.Context(), u.Email())
		require.NoError(t, err)
		require.Equal(t, u.ID(), byEmail.ID())
		require.Equal(t, u.PasswordHash(), byEmail.PasswordHash())
		require.Equal(t, user.RoleAdmin, byEmail.Role())
		require.True(t, u.CreatedAt().Equal(byEmail.CreatedAt()))

		u.UpdateProfile(fixtures.MustName("Pau Bonsai"), fixtures.MustTimezone("Atlantic/Canary"), u.CreatedAt().Add(time.Hour))
		require.NoError(t, u.ChangePassword("other-hash", u.CreatedAt().Add(time.Hour)))
		require.NoError(t, repo.Update(t.Context(), u))
		byID, err := repo.FindByID(t.Context(), u.ID())
		require.NoError(t, err)
		require.Equal(t, "Pau Bonsai", byID.Name().String())
		require.Equal(t, "Atlantic/Canary", byID.Timezone().String())
		require.Equal(t, "other-hash", byID.PasswordHash())
		require.True(t, u.UpdatedAt().Equal(byID.UpdatedAt()))
		require.Equal(t, user.DefaultReminders(), byID.Reminders())

		u.SetReminders(fixtures.MustReminders("bonsai-pau", "07:45:30", "en"), u.CreatedAt().Add(2*time.Hour))
		require.NoError(t, repo.Update(t.Context(), u))
		byID, err = repo.FindByID(t.Context(), u.ID())
		require.NoError(t, err)
		require.Equal(t, u.Reminders(), byID.Reminders())
		require.Equal(t, care.DefaultDosing(), byID.Dosing())

		dosing, err := care.NewDosing(9.5, 45)
		require.NoError(t, err)
		require.NoError(t, u.SetDosing(dosing, u.CreatedAt().Add(3*time.Hour)))
		require.NoError(t, repo.Update(t.Context(), u))
		byID, err = repo.FindByID(t.Context(), u.ID())
		require.NoError(t, err)
		require.Equal(t, dosing, byID.Dosing())
		require.Equal(t, alert.DefaultThresholds(), byID.AlertThresholds())

		thresholds := alert.Thresholds{Postponements: 5, WireOnMonths: 4, CaseQuietDays: 21, TreeForgottenDays: 90, TreeNoPhotoMonths: 12}
		require.NoError(t, u.SetAlertThresholds(thresholds, u.CreatedAt().Add(4*time.Hour)))
		require.NoError(t, repo.Update(t.Context(), u))
		byID, err = repo.FindByID(t.Context(), u.ID())
		require.NoError(t, err)
		require.Equal(t, thresholds, byID.AlertThresholds())
	})

	t.Run(`Given an existing user,
	when users are added with AddFirst, with a repeated email or are not found,
	then it returns the domain errors`, func(t *testing.T) {
		t.Parallel()
		repo := postgres.NewUserRepository(newPool(t), tracer())
		require.NoError(t, repo.Add(t.Context(), fixtures.UserBuilder{}.Build()))

		require.ErrorIs(t, repo.AddFirst(t.Context(), fixtures.UserBuilder{ID: new(uuid.New()), Email: new("other@example.com")}.Build()), user.ErrRegistrationClosed)
		require.ErrorIs(t, repo.Add(t.Context(), fixtures.UserBuilder{ID: new(uuid.New())}.Build()), user.ErrEmailInUse)
		member := fixtures.UserBuilder{ID: new(uuid.New()), Email: new("other@example.com"), Role: new(user.RoleMember)}.Build()
		require.NoError(t, repo.Add(t.Context(), member))
		stored, err := repo.FindByID(t.Context(), member.ID())
		require.NoError(t, err)
		require.Equal(t, user.RoleMember, stored.Role())
		_, err = repo.FindByID(t.Context(), uuid.New())
		require.ErrorIs(t, err, user.ErrNotFound)
		_, err = repo.FindByEmail(t.Context(), fixtures.MustEmail("nobody@example.com"))
		require.ErrorIs(t, err, user.ErrNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), fixtures.UserBuilder{ID: new(uuid.New())}.Build()), user.ErrNotFound)
	})

	t.Run(`Given an empty users table,
	when ten owners are created at the same time with AddFirst,
	then only one of them is stored`, func(t *testing.T) {
		t.Parallel()
		repo := postgres.NewUserRepository(newPool(t), tracer())
		var wg sync.WaitGroup
		errs := make(chan error, 10)
		for i := range 10 {
			wg.Go(func() {
				u := fixtures.UserBuilder{ID: new(uuid.New()), Email: new(uuid.NewString()[:8] + "@example.com"), Name: new("Owner " + string(rune('A'+i)))}.Build()
				errs <- repo.AddFirst(t.Context(), u)
			})
		}
		wg.Wait()
		close(errs)

		created := 0
		for err := range errs {
			if err == nil {
				created++
				continue
			}
			require.ErrorIs(t, err, user.ErrRegistrationClosed)
		}
		require.Equal(t, 1, created)
		count, err := repo.Count(t.Context())
		require.NoError(t, err)
		require.Equal(t, 1, count)
	})
}
