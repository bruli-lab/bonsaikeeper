package web_test

import (
	"archive/zip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func unzip(t *testing.T, body string) map[string]string {
	t.Helper()
	archive, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	require.NoError(t, err)
	files := map[string]string{}
	for _, f := range archive.File {
		reader, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.NoError(t, reader.Close())
		require.NotContains(t, files, f.Name)
		files[f.Name] = string(data)
	}
	return files
}

func TestExport(t *testing.T) {
	t.Parallel()
	firstTree, secondTree, slashTree, soap := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	photoID, twinID, slashID, labelID, lostID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	fill := func(o *envOptions) {
		o.trees = []app.TreeView{
			{
				ID: firstTree, Name: "Savina", Species: "Savina", ScientificName: "Juniperus sabina", AcquiredOn: "2024-03-15", Source: "nursery",
				Status: "active", Notes: "Torta; \"vella\"",
			},
			{ID: secondTree, Name: "savina", Species: "Savina", ScientificName: "Juniperus sabina", Status: "sold"},
		}
		o.deletedTrees = []app.TreeView{
			{ID: slashTree, Name: "../Om", Species: "Om", Status: "active", DeletedAt: time.Date(2026, time.December, 3, 23, 30, 0, 0, time.UTC)},
		}
		o.applications = []app.ApplicationView{{
			ID: uuid.New(), AppliedOn: "2026-11-20", Method: "spray", Notes: "Sense vent",
			Products: app.ProductDoses{{Name: "Re-cobre", Dose: "3 g/L"}, {Name: "Bio-Rend"}},
			Trees:    []app.NamedRef{{Name: "Savina"}, {Name: "savina"}}, Species: []app.NamedRef{{Name: "Savina"}},
		}}
		o.works = []app.WorkView{{ID: uuid.New(), Kind: "pinching", On: "2026-11-25", Trees: []app.NamedRef{{Name: "Savina"}}}}
		o.files = map[uuid.UUID]string{photoID: "image/jpeg", twinID: "image/png", slashID: "image/webp", labelID: "image/jpeg"}
		o.export = app.ExportView{Data: []byte(`{"version":1}`), Photos: []app.ExportPhotoView{
			{ID: photoID, SubjectID: firstTree, Subject: "Savina", TakenOn: "2026-05-01", Format: "jpeg"},
			{ID: twinID, SubjectID: secondTree, Subject: "savina", TakenOn: "2026-05-01", Format: "png"},
			{ID: lostID, SubjectID: firstTree, Subject: "Savina", TakenOn: "2025-05-01", Format: "jpeg"},
			{ID: slashID, SubjectID: slashTree, Subject: "../Om", TakenOn: "2025-04-01", Format: "webp"},
			{ID: labelID, SubjectID: soap, Subject: "Sabó", Label: true, TakenOn: "2025-04-01", Format: "jpeg"},
		}}
	}

	t.Run(`Given a visitor,
	when the export is requested,
	then they are sent to the login page`, func(t *testing.T) {
		t.Parallel()
		resp := newEnv(t, fill).get(t, "/profile/export", false)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	})

	t.Run(`Given an owner with trees, history and photos,
	when they download the export,
	then the ZIP has the CSV files, the JSON, the original photos and the list of the missing ones`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, fill)
		resp := e.get(t, "/profile/export", true)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "application/zip", resp.Header.Get("Content-Type"))
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		require.Equal(t, `attachment; filename="bonsai-keeper-`+todayIn(t, "Europe/Madrid")+`.zip"`, resp.Header.Get("Content-Disposition"))
		lost := "fotos/Savina/2025-05-01_" + lostID.String() + ".jpg"
		require.Equal(t, map[string]string{
			"arbres.csv": "\ufeffNom;Espècie;Nom científic;Data d'adquisició;Origen;Estat;Esborrat el;Notes\r\n" +
				"Savina;Savina;Juniperus sabina;2024-03-15;Viver;Actiu;;\"Torta; \"\"vella\"\"\"\r\n" +
				"savina;Savina;Juniperus sabina;;;Venut;;\r\n" +
				"../Om;Om;;;;Actiu;2026-12-04;\r\n",
			"historial.csv": "\ufeffData;Tipus;Detall;Mètode;Arbres;Espècie;Notes\r\n" +
				"2026-11-25;Treball;Pinçat;;Savina;;\r\n" +
				"2026-11-20;Aplicació;Re-cobre (3 g/L) + Bio-Rend;Polvorització;Savina, savina;Savina;Sense vent\r\n",
			"dades.json": `{"version":1}`,
			"fotos/Savina/2026-05-01_" + photoID.String() + ".jpg":    "original bytes",
			"fotos/savina (2)/2026-05-01_" + twinID.String() + ".png": "original bytes",
			"fotos/-Om/2025-04-01_" + slashID.String() + ".webp":      "original bytes",
			"etiquetes/Sabó/2025-04-01_" + labelID.String() + ".jpg":  "original bytes",
			"fotos-que-falten.txt": lost + "\n",
		}, unzip(t, resp.Body))
		for _, q := range e.queriesOf(app.ReadPhotoQueryName) {
			require.Equal(t, e.user.ID, q.(app.ReadPhotoQuery).UserID)
		}
	})

	t.Run(`Given an English interface,
	when the export is downloaded,
	then the names are in English and the CSV files use commas`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, fill)
		req := newRequest(t, http.MethodGet, "/profile/export", nil)
		req.Header.Set("Accept-Language", "en")
		e.logIn(req)
		files := unzip(t, serve(e.handler, req).Body)
		require.Contains(t, files["history.csv"], "2026-11-25,Work,")
		require.Contains(t, files, "data.json")
		require.Contains(t, files, "photos/Savina/2026-05-01_"+photoID.String()+".jpg")
	})

	t.Run(`Given data that cannot be read,
	when the export is requested,
	then the error page is shown instead of a file`, func(t *testing.T) {
		t.Parallel()
		resp := newEnv(t, func(o *envOptions) { o.exportErr = errTest }).get(t, "/profile/export", true)
		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		require.Empty(t, resp.Header.Get("Content-Disposition"))
	})

	t.Run(`Given a storage that fails halfway,
	when the export is downloaded,
	then the response is aborted, so the browser does not keep a broken file`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			fill(o)
			o.photoErrs = map[uuid.UUID]error{twinID: errTest}
		})
		req := newRequest(t, http.MethodGet, "/profile/export", nil)
		e.logIn(req)
		require.PanicsWithValue(t, http.ErrAbortHandler, func() { e.handler.ServeHTTP(httptest.NewRecorder(), req) })
	})

	t.Run(`Given an owner,
	when they open the profile,
	then it links to the export`, func(t *testing.T) {
		t.Parallel()
		require.Contains(t, newEnv(t, nil).get(t, "/profile", true).Body, `href="/profile/export"`)
	})
}
