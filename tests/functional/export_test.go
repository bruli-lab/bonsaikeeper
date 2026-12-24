//go:build functional

package functional_test

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func exportedFiles(t *testing.T, page harness.Page) map[string]string {
	t.Helper()
	require.Equal(t, http.StatusOK, page.Status)
	archive, err := zip.NewReader(strings.NewReader(page.Body), int64(len(page.Body)))
	require.NoError(t, err)
	files := map[string]string{}
	for _, f := range archive.File {
		reader, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		files[f.Name] = string(data)
	}
	return files
}

func TestExport(t *testing.T) {
	t.Parallel()
	t.Run(`Given an owner with a tree and its photo and a member without trees,
	when each one downloads their data,
	then the owner gets the original photo and the member gets nothing of the owner`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		page := anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		require.Equal(t, "/", page.Path)
		nejikan := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Magraner 'Nejikan'")
		treeURL := app.BaseURL + "/trees/" + addTree(t, owner, app, "Magraner gran", nejikan, "active")
		original := fixtures.JPEG(fixtures.ImageOptions{Width: 600, Height: 400, TakenAt: time.Date(2025, time.April, 2, 9, 30, 0, 0, time.UTC)})
		owner.PostFiles(t, treeURL+"/photos", []harness.File{{Field: "photos", Name: "a.jpg", Data: original}}, nil)
		photoID := photoIDs(owner.Get(t, treeURL).Body)[0]

		require.Contains(t, owner.Get(t, app.BaseURL+"/profile").Body, `href="/profile/export"`)
		files := exportedFiles(t, owner.Get(t, app.BaseURL+"/profile/export"))
		require.Equal(t, string(original), files["fotos/Magraner gran/2025-04-02_"+photoID+".jpg"])
		require.Contains(t, files["arbres.csv"], "Magraner gran;")
		require.NotContains(t, files, "fotos-que-falten.txt")
		require.True(t, json.Valid([]byte(files["dades.json"])))
		require.Contains(t, files["dades.json"], photoID)

		files = exportedFiles(t, anna.Get(t, app.BaseURL+"/profile/export"))
		require.Len(t, files, 3)
		require.NotContains(t, files["dades.json"], photoID)
		require.NotContains(t, files["dades.json"], "Magraner gran")
		require.NotContains(t, files["arbres.csv"], "Magraner gran")
	})
}
