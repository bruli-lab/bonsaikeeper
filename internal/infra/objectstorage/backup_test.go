//go:build infra

package objectstorage_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/objectstorage"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestBackupStore(t *testing.T) {
	t.Parallel()
	stores := objectstorage.NewBackupStores(noop.NewTracerProvider().Tracer("test"))
	secret, err := backup.ParseSecret(secretKey)
	require.NoError(t, err)
	wrong, err := backup.ParseSecret("wrong")
	require.NoError(t, err)

	t.Run(`Given an existing bucket,
	when objects are stored, listed and deleted,
	then the list has the sizes of the ones under the prefix`, func(t *testing.T) {
		t.Parallel()
		bucket := "copy-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
		require.NoError(t, newStorage(t, storageConfig(bucket)).EnsureBucket(t.Context()))
		store := stores.Open(&backup.Destination{Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, AccessKey: accessKey}, secret)

		found, err := store.List(t.Context(), "bonsai/photos/")
		require.NoError(t, err)
		require.Empty(t, found)
		require.NoError(t, store.Put(t.Context(), "bonsai/photos/a.jpg", "image/jpeg", []byte("12345")))
		require.NoError(t, store.Put(t.Context(), "bonsai/photos/b.jpg", "image/jpeg", []byte("123")))
		require.NoError(t, store.Put(t.Context(), "bonsai/data/c.json", "application/json", []byte("{}")))
		require.NoError(t, store.Delete(t.Context(), "bonsai/photos/b.jpg"))
		found, err = store.List(t.Context(), "bonsai/photos/")
		require.NoError(t, err)
		require.Equal(t, map[string]int64{"bonsai/photos/a.jpg": 5}, found)

		data, err := store.Get(t.Context(), "bonsai/photos/a.jpg", 5)
		require.NoError(t, err)
		require.Equal(t, "12345", string(data))
		_, err = store.Get(t.Context(), "bonsai/photos/a.jpg", 4)
		require.ErrorIs(t, err, backup.ErrInvalidCopy)
		_, err = store.Get(t.Context(), "bonsai/photos/b.jpg", 5)
		require.ErrorIs(t, err, backup.ErrFileNotFound)

		denied := stores.Open(&backup.Destination{Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, AccessKey: accessKey}, wrong)
		require.ErrorIs(t, denied.Put(t.Context(), "bonsai/x", "text/plain", []byte("x")), backup.ErrDenied)
	})

	t.Run(`Given a bucket that does not exist and an address where nobody listens,
	when they are listed,
	then each error says why`, func(t *testing.T) {
		t.Parallel()
		_, err := stores.Open(&backup.Destination{Endpoint: endpoint, Region: "us-east-1", Bucket: "no-such-bucket", AccessKey: accessKey}, secret).List(t.Context(), "a")
		require.ErrorIs(t, err, backup.ErrBucketNotFound)
		_, err = stores.Open(&backup.Destination{Endpoint: "http://127.0.0.1:1", Region: "us-east-1", Bucket: "copy", AccessKey: accessKey}, secret).List(t.Context(), "a")
		require.ErrorIs(t, err, backup.ErrUnreachable)
	})

	t.Run(`Given an address that is not an S3 or that redirects,
	when an object is stored,
	then it is rejected and the redirect is not followed`, func(t *testing.T) {
		t.Parallel()
		followed := false
		other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
		t.Cleanup(other.Close)
		for _, status := range []int{http.StatusMethodNotAllowed, http.StatusTemporaryRedirect} {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Location", other.URL)
				w.WriteHeader(status)
			}))
			t.Cleanup(server.Close)
			store := stores.Open(&backup.Destination{Endpoint: server.URL, Region: "us-east-1", Bucket: "copy", AccessKey: accessKey}, secret)
			require.ErrorIs(t, store.Put(t.Context(), "a", "text/plain", []byte("x")), backup.ErrRejected)
		}
		require.False(t, followed)
	})
}
