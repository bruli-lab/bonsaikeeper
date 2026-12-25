//go:build functional

package functional_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestRecovery(t *testing.T) {
	t.Parallel()
	t.Run(`Given the copy of an app with trees and photos,
	when a new app recovers it,
	then a copy of the new app has the same data and the same photos`, func(t *testing.T) {
		t.Parallel()
		start := func() *harness.App {
			return harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: []string{
				"BACKUP_SECRET_KEY=Ym9uc2FpLWtlZXBlci1kZXYtYmFja3VwLWtleS0wMDE=", "BACKUP_TICK=200ms",
			}})
		}
		bucket := harness.NewBucket(t)
		form := func(folder string) url.Values {
			return url.Values{
				"backup_endpoint": {bucket.Endpoint}, "backup_bucket": {bucket.Name}, "backup_folder": {folder}, "backup_access_key": {bucket.AccessKey},
				"backup_secret": {bucket.SecretKey}, "backup_frequency": {"manual"}, "backup_run_at": {"03:00"},
			}
		}
		waitFor := func(app *harness.App, browser *harness.Browser, text string) {
			require.Eventually(t, func() bool { return strings.Contains(browser.Get(t, app.BaseURL+"/profile").Body, text) }, 20*time.Second, 100*time.Millisecond, app.Logs)
		}
		makeCopy := func(app *harness.App, browser *harness.Browser, folder string) {
			browser.Post(t, app.BaseURL+"/profile/backup", form(folder))
			browser.Post(t, app.BaseURL+"/profile/backup/run", nil)
			waitFor(app, browser, "Última còpia:")
		}

		old := start()
		owner := setUpOwner(t, old)
		nejikan := speciesOption(t, owner.Get(t, old.BaseURL+"/trees/new").Body, "Magraner 'Nejikan'")
		treeID := addTree(t, owner, old, "Magraner gran", nejikan, "active")
		original := fixtures.JPEG(fixtures.ImageOptions{Width: 600, Height: 400})
		owner.PostFiles(t, old.BaseURL+"/trees/"+treeID+"/photos", []harness.File{
			{Field: "photos", Name: "a.jpg", Data: original}, {Field: "photos", Name: "b.jpg", Data: fixtures.JPEG(fixtures.ImageOptions{Width: 300, Height: 500})},
		}, nil)
		makeCopy(old, owner, "old")

		renewed := start()
		again := setUpOwner(t, renewed)
		require.Contains(t, again.Get(t, renewed.BaseURL+"/profile").Body, "Per recuperar una còpia, omple les dades")
		require.Contains(t, again.Post(t, renewed.BaseURL+"/profile/backup", form("old")).Body, `href="/profile/recovery"`)
		day := today(t).Format(time.DateOnly)
		require.Contains(t, again.Get(t, renewed.BaseURL+"/profile/recovery").Body, "/profile/recovery/"+day)
		require.Contains(t, again.Get(t, renewed.BaseURL+"/profile/recovery/"+day).Body, "Fotos: 2")
		again.Post(t, renewed.BaseURL+"/profile/recovery", url.Values{"copy": {day}})
		waitFor(renewed, again, "2 fotos.")

		page := again.Get(t, renewed.BaseURL+"/trees/"+treeID).Body
		require.Contains(t, page, "Magraner gran")
		require.Len(t, photoIDs(page), len(photoIDs(owner.Get(t, old.BaseURL+"/trees/"+treeID).Body)))
		for _, size := range []string{"thumb", "medium", "original"} {
			require.Equal(t, http.StatusOK, again.Get(t, renewed.BaseURL+"/photos/"+photoIDs(page)[0]+"/"+size).Status)
		}
		makeCopy(renewed, again, "new")
		files := bucket.Files(t)
		photos := 0
		for key, data := range files {
			if name, found := strings.CutPrefix(key, "old/photos/"); found {
				require.Equal(t, data, files["new/photos/"+name])
				photos++
			}
		}
		require.Equal(t, 2, photos)
		before, after := copiedRows(t, files["old/data/"+day+".json"]), copiedRows(t, files["new/data/"+day+".json"])
		require.NotEmpty(t, before["trees"])
		for name := range before {
			require.ElementsMatch(t, before[name], after[name], name)
		}
		require.Contains(t, again.Get(t, renewed.BaseURL+"/profile").Body, "Mira les còpies")
		seen := again.Get(t, renewed.BaseURL+"/profile/recovery/"+day).Body
		require.Contains(t, seen, "Fotos: 2")
		require.NotContains(t, seen, `action="/profile/recovery"`)
		require.NotContains(t, renewed.Logs(), bucket.SecretKey)
	})
}

func copiedRows(t *testing.T, data string) map[string][]string {
	t.Helper()
	var doc struct {
		Tables map[string][]map[string]any `json:"tables"`
	}
	require.NoError(t, json.Unmarshal([]byte(data), &doc))
	tables := map[string][]string{}
	for name, rows := range doc.Tables {
		for _, row := range rows {
			delete(row, "owner_id")
			delete(row, "user_id")
			if name == "users" {
				delete(row, "id")
				delete(row, "created_at")
			}
			encoded, err := json.Marshal(row)
			require.NoError(t, err)
			tables[name] = append(tables[name], string(encoded))
		}
	}
	return tables
}
