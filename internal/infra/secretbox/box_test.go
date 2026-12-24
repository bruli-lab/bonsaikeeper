package secretbox_test

import (
	"bytes"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/secretbox"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestBox(t *testing.T) {
	t.Parallel()
	t.Run(`Given a sealed secret,
	when it is opened by its owner, by another one and with another key,
	then only its owner with the same key gets it`, func(t *testing.T) {
		t.Parallel()
		box, err := secretbox.New(bytes.Repeat([]byte("a"), 32))
		require.NoError(t, err)
		other, err := secretbox.New(bytes.Repeat([]byte("b"), 32))
		require.NoError(t, err)
		owner := uuid.New()
		secret, err := backup.ParseSecret("very-hidden")
		require.NoError(t, err)

		sealed, err := box.Seal(owner, secret)
		require.NoError(t, err)
		again, err := box.Seal(owner, secret)
		require.NoError(t, err)

		require.NotContains(t, string(sealed), "hidden")
		require.NotEqual(t, sealed, again)
		opened, err := box.Open(owner, sealed)
		require.NoError(t, err)
		require.Equal(t, "very-hidden", opened.Value())
		_, err = box.Open(uuid.New(), sealed)
		require.ErrorIs(t, err, backup.ErrSecretUnusable)
		_, err = other.Open(owner, sealed)
		require.ErrorIs(t, err, backup.ErrSecretUnusable)
		_, err = box.Open(owner, nil)
		require.ErrorIs(t, err, backup.ErrSecretUnusable)
	})

	t.Run(`Given a key of a wrong size,
	when New function is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		_, err := secretbox.New([]byte("short"))
		require.Error(t, err)
	})
}
