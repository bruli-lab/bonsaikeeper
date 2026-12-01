//go:build infra

package objectstorage_test

import (
	"io"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/objectstorage"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func newStorage(t *testing.T, conf *config.Storage) *objectstorage.S3 {
	t.Helper()
	return objectstorage.New(conf, noop.NewTracerProvider().Tracer("test"))
}

func readAll(t *testing.T, body io.ReadCloser) string {
	t.Helper()
	defer func() { require.NoError(t, body.Close()) }()
	data, err := io.ReadAll(body)
	require.NoError(t, err)
	return string(data)
}

func TestS3_EnsureBucket(t *testing.T) {
	t.Parallel()
	t.Run(`Given a bucket that does not exist,
	when EnsureBucket is called twice,
	then it creates the bucket once and objects can be stored`, func(t *testing.T) {
		t.Parallel()
		storage := newStorage(t, storageConfig("bucket-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:12]))

		require.NoError(t, storage.EnsureBucket(t.Context()))
		require.NoError(t, storage.EnsureBucket(t.Context()))

		require.NoError(t, storage.Put(t.Context(), uuid.New(), photo.Thumb, "image/jpeg", []byte("thumb")))
	})

	t.Run(`Given wrong credentials,
	when EnsureBucket is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		conf := storageConfig("bonsai-photos")
		conf.SecretKey = "wrong"

		require.Error(t, newStorage(t, conf).EnsureBucket(t.Context()))
	})
}

func TestS3_RoundTrip(t *testing.T) {
	t.Parallel()
	storage := newStorage(t, storageConfig("bonsai-photos"))
	require.NoError(t, storage.EnsureBucket(t.Context()))

	t.Run(`Given the three sizes of a photo,
	when they are stored, read and deleted,
	then every step works and the photo is gone at the end`, func(t *testing.T) {
		t.Parallel()
		id, other := uuid.New(), uuid.New()
		for _, size := range photo.Sizes {
			require.NoError(t, storage.Put(t.Context(), id, size, "image/jpeg", []byte("data of "+size.String())))
		}
		require.NoError(t, storage.Put(t.Context(), other, photo.Thumb, "image/jpeg", []byte("other")))

		for _, size := range photo.Sizes {
			body, err := storage.Get(t.Context(), id, size)
			require.NoError(t, err)
			require.Equal(t, "data of "+size.String(), readAll(t, body))
		}

		require.NoError(t, storage.Delete(t.Context(), id))
		require.NoError(t, storage.Delete(t.Context(), id))

		for _, size := range photo.Sizes {
			_, err := storage.Get(t.Context(), id, size)
			require.ErrorIs(t, err, photo.ErrNotFound)
		}
		body, err := storage.Get(t.Context(), other, photo.Thumb)
		require.NoError(t, err)
		require.Equal(t, "other", readAll(t, body))
	})

	t.Run(`Given a photo that was never stored,
	when Get is called,
	then it returns not found`, func(t *testing.T) {
		t.Parallel()

		_, err := storage.Get(t.Context(), uuid.New(), photo.Medium)

		require.ErrorIs(t, err, photo.ErrNotFound)
	})
}

func TestKey(t *testing.T) {
	t.Parallel()
	t.Run(`Given a photo id and a size,
	when Key is called,
	then it returns the object key`, func(t *testing.T) {
		t.Parallel()
		id := uuid.MustParse("9e4f6a8b-2c3d-4e5f-8a7b-3c5d7e9f1a2b")

		require.Equal(t, "photos/9e4f6a8b-2c3d-4e5f-8a7b-3c5d7e9f1a2b/medium", objectstorage.Key(id, photo.Medium))
	})
}
