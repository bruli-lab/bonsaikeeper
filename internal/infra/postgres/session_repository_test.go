//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func newSession(t *testing.T, userID uuid.UUID, now time.Time, ttl time.Duration) (session.Token, *session.Session) {
	t.Helper()
	token, err := session.GenerateToken()
	require.NoError(t, err)
	s, err := session.New(token, userID, now, ttl)
	require.NoError(t, err)
	return token, s
}

func TestSessionRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given a user with three sessions, one of them expired,
	when expired and other sessions are deleted,
	then only the kept session remains`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		u := fixtures.UserBuilder{}.Build()
		require.NoError(t, postgres.NewUserRepository(pool, tracer()).Add(t.Context(), u))
		repo := postgres.NewSessionRepository(pool, tracer())
		now := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
		keep, kept := newSession(t, u.ID(), now, time.Hour)
		other, otherSession := newSession(t, u.ID(), now, time.Hour)
		old, oldSession := newSession(t, u.ID(), now.Add(-2*time.Hour), time.Hour)
		for _, s := range []*session.Session{kept, otherSession, oldSession} {
			require.NoError(t, repo.Add(t.Context(), s))
		}

		found, err := repo.FindByTokenHash(t.Context(), keep.Hash())
		require.NoError(t, err)
		require.Equal(t, u.ID(), found.UserID())
		require.True(t, kept.ExpiresAt().Equal(found.ExpiresAt()))

		require.NoError(t, repo.DeleteExpired(t.Context(), now))
		_, err = repo.FindByTokenHash(t.Context(), old.Hash())
		require.ErrorIs(t, err, session.ErrNotFound)

		require.NoError(t, repo.DeleteOthers(t.Context(), u.ID(), keep.Hash()))
		_, err = repo.FindByTokenHash(t.Context(), other.Hash())
		require.ErrorIs(t, err, session.ErrNotFound)
		_, err = repo.FindByTokenHash(t.Context(), keep.Hash())
		require.NoError(t, err)

		require.NoError(t, repo.Delete(t.Context(), keep.Hash()))
		_, err = repo.FindByTokenHash(t.Context(), keep.Hash())
		require.ErrorIs(t, err, session.ErrNotFound)
	})
}
