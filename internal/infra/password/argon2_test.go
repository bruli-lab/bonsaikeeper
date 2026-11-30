package password_test

import (
	"context"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/password"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func newHasher() *password.Argon2Hasher {
	return password.NewArgon2Hasher(noop.NewTracerProvider().Tracer("test"))
}

func TestArgon2Hasher(t *testing.T) {
	t.Parallel()
	secret := fixtures.MustPassword("a-very-long-password")

	t.Run(`Given a password,
	when it is hashed twice and verified,
	then the hashes are salted Argon2id and only the right password is accepted`, func(t *testing.T) {
		t.Parallel()
		hasher := newHasher()

		first, err := hasher.Hash(t.Context(), secret)
		require.NoError(t, err)
		second, err := hasher.Hash(t.Context(), secret)
		require.NoError(t, err)

		require.True(t, strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$"))
		require.NotEqual(t, first, second)
		require.NoError(t, hasher.Verify(t.Context(), secret, first))
		require.ErrorIs(t, hasher.Verify(t.Context(), fixtures.MustPassword("another-long-password"), first), user.ErrInvalidCredentials)
	})

	t.Run(`Given an empty password,
	when it is hashed or verified,
	then it is rejected`, func(t *testing.T) {
		t.Parallel()
		hasher := newHasher()

		_, err := hasher.Hash(t.Context(), user.Password{})
		require.ErrorIs(t, err, user.ErrInvalidPassword)
		require.ErrorIs(t, hasher.Verify(t.Context(), user.Password{}, "hash"), user.ErrInvalidCredentials)
	})

	for _, encoded := range []string{
		"",
		"$argon2i$v=19$m=19456,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=999999,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2hvcnQ$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
		"$argon2id$v=19$m=19456,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$AAAA",
	} {
		t.Run(`Given the malformed hash `+encoded+`,
		when Verify method is called,
		then it returns an error that is not a credentials error`, func(t *testing.T) {
			t.Parallel()

			err := newHasher().Verify(t.Context(), secret, encoded)

			require.Error(t, err)
			require.NotErrorIs(t, err, user.ErrInvalidCredentials)
		})
	}

	t.Run(`Given a cancelled context,
	when Hash method is called,
	then it returns the context error`, func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := newHasher().Hash(ctx, secret)

		require.ErrorIs(t, err, context.Canceled)
	})
}
