//go:build functional

package functional_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var photoLink = regexp.MustCompile(`href="/trees/[0-9a-f-]{36}/photos/([0-9a-f-]{36})"`)

func photoIDs(body string) []string {
	var ids []string
	seen := map[string]bool{}
	for _, match := range photoLink.FindAllStringSubmatch(body, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			ids = append(ids, match[1])
		}
	}
	return ids
}

func newPhoto(t *testing.T, before []string, body string) string {
	t.Helper()
	for _, id := range photoIDs(body) {
		known := false
		for _, old := range before {
			known = known || old == id
		}
		if !known {
			return id
		}
	}
	t.Fatalf("no new photo in the page")
	return ""
}

func imageSize(t *testing.T, page harness.Page) image.Point {
	t.Helper()
	require.Equal(t, http.StatusOK, page.Status)
	require.Equal(t, "image/jpeg", page.Header.Get("Content-Type"))
	img, err := jpeg.Decode(bytes.NewReader([]byte(page.Body)))
	require.NoError(t, err)
	return img.Bounds().Size()
}

func today(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Madrid")
	require.NoError(t, err)
	return time.Now().In(loc)
}

func TestTreePhotos(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a tree and a member,
	when the owner uploads, describes, compares and deletes photos of the tree,
	then the photos are stored with their thumbnails and only the owner can see them`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		nejikan := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Magraner 'Nejikan'")
		treeID := addTree(t, owner, app, "Magraner del balcó", nejikan, "active")
		treeURL := app.BaseURL + "/trees/" + treeID
		rotated := fixtures.JPEG(fixtures.ImageOptions{Width: 1200, Height: 800, Orientation: 6, TakenAt: time.Date(2025, time.April, 2, 9, 30, 0, 0, time.UTC)})

		page := owner.Get(t, treeURL)
		require.Contains(t, page.Body, "Encara no hi ha cap foto d&#39;aquest arbre.")
		page = owner.PostFiles(t, treeURL+"/photos", []harness.File{{Field: "photos", Name: "IMG_0001.JPG", Data: rotated}}, nil)
		require.Equal(t, "/trees/"+treeID+"?saved=photos", page.Path)
		require.Contains(t, page.Body, "S&#39;han afegit les fotos.")
		require.Contains(t, page.Body, "02/04/2025")
		jpegID := photoIDs(page.Body)[0]

		fetch := http.Header{"X-Requested-With": {"fetch"}}
		page = owner.PostFiles(t, treeURL+"/photos", []harness.File{{Field: "photos", Name: "scan.png", Data: fixtures.PNG(300, 200)}}, fetch)
		require.Equal(t, http.StatusNoContent, page.Status)
		page = owner.Get(t, treeURL)
		pngID := newPhoto(t, []string{jpegID}, page.Body)
		require.Contains(t, page.Body, today(t).Format("02/01/2006"))
		require.Contains(t, page.Body, `<h3 id="year-2025">2025</h3>`)
		require.Contains(t, page.Body, `src="/photos/`+pngID+`/medium"`)
		require.Contains(t, page.Body, `href="/trees/`+treeID+`/compare"`)

		require.Equal(t, image.Pt(320, 480), imageSize(t, owner.Get(t, app.BaseURL+"/photos/"+jpegID+"/thumb")))
		require.Equal(t, image.Pt(800, 1200), imageSize(t, owner.Get(t, app.BaseURL+"/photos/"+jpegID+"/medium")))
		original := owner.Get(t, app.BaseURL+"/photos/"+jpegID+"/original")
		require.Equal(t, http.StatusOK, original.Status)
		require.Equal(t, string(rotated), original.Body)
		require.Equal(t, "private, max-age=31536000, immutable", original.Header.Get("Cache-Control"))
		pngOriginal := owner.Get(t, app.BaseURL+"/photos/"+pngID+"/original")
		require.Equal(t, "image/png", pngOriginal.Header.Get("Content-Type"))

		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/photos/"+jpegID+"/thumb").Status)
		require.Equal(t, http.StatusNotFound, anna.Get(t, treeURL+"/photos/"+jpegID).Status)
		require.Equal(t, http.StatusNotFound, anna.PostFiles(t, treeURL+"/photos", []harness.File{{Field: "photos", Name: "a.png", Data: fixtures.PNG(10, 10)}}, nil).Status)

		heic := owner.PostFiles(t, treeURL+"/photos", []harness.File{{Field: "photos", Name: "IMG_2.HEIC", Data: []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")}},
			fetch)
		require.Equal(t, http.StatusUnprocessableEntity, heic.Status)
		var failure map[string]string
		require.NoError(t, json.Unmarshal([]byte(heic.Body), &failure))
		require.Contains(t, failure["error"], "«IMG_2.HEIC»: Aquest format no s'admet")

		tomorrow := today(t).AddDate(0, 0, 1).Format(time.DateOnly)
		page = owner.Post(t, treeURL+"/photos/"+pngID, url.Values{"taken_on": {tomorrow}, "caption": {"Scan"}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		page = owner.Post(t, treeURL+"/photos/"+pngID, url.Values{"taken_on": {"2023-01-02"}, "caption": {"  First  styling "}})
		require.Equal(t, "/trees/"+treeID+"/photos/"+pngID+"?saved=described", page.Path)
		require.Contains(t, page.Body, "<h1>02/01/2023</h1>")
		require.Contains(t, page.Body, `value="First styling"`)
		require.Contains(t, page.Body, "2 de 2")

		page = owner.Get(t, app.BaseURL+"/trees")
		require.Contains(t, page.Body, `src="/photos/`+jpegID+`/thumb"`)
		page = owner.Post(t, treeURL+"/photos/"+pngID+"/cover", url.Values{})
		require.Equal(t, "/trees/"+treeID+"/photos/"+pngID+"?saved=cover", page.Path)
		require.Contains(t, page.Body, "És la portada de l&#39;arbre")
		page = owner.Get(t, app.BaseURL+"/trees")
		require.Contains(t, page.Body, `src="/photos/`+pngID+`/thumb"`)

		page = owner.Get(t, treeURL+"/compare")
		require.Equal(t, http.StatusOK, page.Status)
		require.Regexp(t, `(?s)/photos/`+pngID+`/medium.*<strong>Abans</strong>.*/photos/`+jpegID+`/medium.*<strong>Després</strong>`, page.Body)

		page = owner.Post(t, treeURL+"/photos/"+pngID+"/delete", url.Values{})
		require.Equal(t, "/trees/"+treeID+"?saved=photo_deleted", page.Path)
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/photos/"+pngID+"/thumb").Status)
		page = owner.Get(t, app.BaseURL+"/trees")
		require.Contains(t, page.Body, `src="/photos/`+jpegID+`/thumb"`)

		owner.Post(t, treeURL+"/delete", url.Values{})
		require.Equal(t, http.StatusNotFound, owner.Get(t, treeURL).Status)
		require.Equal(t, http.StatusOK, owner.Get(t, app.BaseURL+"/photos/"+jpegID+"/thumb").Status)
	})
}

var productLink = regexp.MustCompile(`href="/products/([0-9a-f-]{36})"[^>]*>\s*<span class="bk-species-name">Sulfatodyo</span>`)

func TestProductLabels(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner, who is the admin, and a member,
	when the owner uploads, replaces and deletes the label photo of a catalog product,
	then the member sees the label but cannot change it`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		match := productLink.FindStringSubmatch(owner.Get(t, app.BaseURL+"/products").Body)
		require.NotNil(t, match)
		productURL := app.BaseURL + "/products/" + match[1]
		label := []harness.File{{Field: "label", Name: "label.jpg", Data: fixtures.JPEG(fixtures.ImageOptions{Width: 640, Height: 480})}}
		labelPhoto := regexp.MustCompile(`<img src="/photos/([0-9a-f-]{36})/medium" alt="Etiqueta de Sulfatodyo">`)

		require.NotContains(t, anna.Get(t, productURL).Body, "Foto de l&#39;etiqueta")
		page := owner.PostFiles(t, productURL+"/label", label, nil)
		require.Equal(t, "/products/"+match[1]+"?saved=label", page.Path)
		first := labelPhoto.FindStringSubmatch(page.Body)
		require.NotNil(t, first)

		page = anna.Get(t, productURL)
		require.Contains(t, page.Body, `src="/photos/`+first[1]+`/medium"`)
		require.NotContains(t, page.Body, "/label")
		require.Equal(t, image.Pt(640, 480), imageSize(t, anna.Get(t, app.BaseURL+"/photos/"+first[1]+"/medium")))
		require.Equal(t, http.StatusNotFound, anna.PostFiles(t, productURL+"/label", label, nil).Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, productURL+"/label/delete", url.Values{}).Status)

		page = owner.PostFiles(t, productURL+"/label", []harness.File{{Field: "label", Name: "notes.txt", Data: []byte("not an image")}}, nil)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "El fitxer no és una imatge vàlida.")

		page = owner.PostFiles(t, productURL+"/label", label, nil)
		second := labelPhoto.FindStringSubmatch(page.Body)
		require.NotNil(t, second)
		require.NotEqual(t, first[1], second[1])
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/photos/"+first[1]+"/medium").Status)

		page = owner.Post(t, productURL+"/label/delete", url.Values{})
		require.Equal(t, "/products/"+match[1]+"?saved=label_deleted", page.Path)
		require.Contains(t, page.Body, "Encara no hi ha cap foto de l&#39;etiqueta.")
		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/photos/"+second[1]+"/medium").Status)
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/photos/"+uuid.NewString()+"/medium").Status)
	})
}
