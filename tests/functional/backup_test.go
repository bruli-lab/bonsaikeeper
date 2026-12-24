//go:build functional

package functional_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestBackup(t *testing.T) {
	t.Parallel()
	t.Run(`Given an owner with a photo and an S3 of their own,
	when they set the copy, ask for it, delete the photo and then break the key,
	then the copy keeps the photo, the failure shows once in ntfy and in the alerts, and the secret never leaves the app`, func(t *testing.T) {
		t.Parallel()
		var notified atomic.Int32
		ntfy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { notified.Add(1) }))
		t.Cleanup(ntfy.Close)
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: []string{
			"BACKUP_SECRET_KEY=Ym9uc2FpLWtlZXBlci1kZXYtYmFja3VwLWtleS0wMDE=", "BACKUP_TICK=200ms",
			"NTFY_URL=" + ntfy.URL, "NTFY_USER=bonsai", "NTFY_PASSWORD=secret",
		}})
		owner := setUpOwner(t, app)
		owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {harness.Topic()}, "reminders_at": {"09:00"}})
		nejikan := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Magraner 'Nejikan'")
		treeURL := app.BaseURL + "/trees/" + addTree(t, owner, app, "Magraner gran", nejikan, "active")
		original := fixtures.JPEG(fixtures.ImageOptions{Width: 600, Height: 400})
		owner.PostFiles(t, treeURL+"/photos", []harness.File{{Field: "photos", Name: "a.jpg", Data: original}}, nil)
		photoID := photoIDs(owner.Get(t, treeURL).Body)[0]
		bucket := harness.NewBucket(t)
		profile := func() string { return owner.Get(t, app.BaseURL+"/profile").Body }
		shows := func(text string) func() bool { return func() bool { return strings.Contains(profile(), text) } }
		form := url.Values{
			"backup_endpoint": {bucket.Endpoint}, "backup_bucket": {bucket.Name}, "backup_folder": {"pau"}, "backup_access_key": {bucket.AccessKey},
			"backup_secret": {bucket.SecretKey}, "backup_frequency": {"manual"}, "backup_run_at": {"03:00"},
		}

		require.Contains(t, owner.Post(t, app.BaseURL+"/profile/backup/test", form).Body, "La connexió funciona")
		require.Empty(t, bucket.Files(t))
		require.Contains(t, owner.Post(t, app.BaseURL+"/profile/backup", form).Body, "Encara no s&#39;ha fet cap còpia")
		owner.Post(t, app.BaseURL+"/profile/backup/run", nil)
		require.Eventually(t, shows("Última còpia:"), 10*time.Second, 100*time.Millisecond, app.Logs)

		files := bucket.Files(t)
		photoKey := "pau/photos/" + photoID + ".jpg"
		require.Len(t, files, 2)
		require.Equal(t, string(original), files[photoKey])
		data := files["pau/data/"+today(t).Format(time.DateOnly)+".json"]
		require.True(t, json.Valid([]byte(data)))
		require.Contains(t, data, "Magraner gran")
		require.NotContains(t, data, "sealed_secret")

		owner.Post(t, treeURL+"/photos/"+photoID+"/delete", nil)
		form.Set("backup_secret", "")
		form.Set("backup_frequency", "daily")
		require.Contains(t, owner.Post(t, app.BaseURL+"/profile/backup", form).Body, "Propera còpia:")
		owner.Post(t, app.BaseURL+"/profile/backup/run", nil)
		require.Eventually(t, shows("0 fotos"), 10*time.Second, 100*time.Millisecond)
		require.Contains(t, bucket.Files(t), photoKey)

		form.Set("backup_secret", "a-wrong-secret")
		owner.Post(t, app.BaseURL+"/profile/backup", form)
		for range 2 {
			owner.Post(t, app.BaseURL+"/profile/backup/run", nil)
			require.Eventually(t, shows("La còpia falla des del"), 10*time.Second, 100*time.Millisecond)
			require.Eventually(t, func() bool { return !strings.Contains(profile(), "La còpia començarà") }, 10*time.Second, 100*time.Millisecond)
		}
		require.Contains(t, owner.Get(t, app.BaseURL+"/alerts").Body, "L&#39;S3 no accepta la clau")
		require.Equal(t, int32(1), notified.Load())
		require.NotContains(t, profile(), "a-wrong-secret")
		require.NotContains(t, app.Logs(), "a-wrong-secret")

		require.NotContains(t, owner.Post(t, app.BaseURL+"/profile/backup/delete", nil).Body, bucket.Name)
		require.Contains(t, bucket.Files(t), photoKey)
	})
}
