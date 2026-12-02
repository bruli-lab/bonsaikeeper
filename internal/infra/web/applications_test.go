package web_test

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	smallPomegranate = app.TreeView{
		ID: uuid.New(), Name: "Magraner petit", SpeciesID: nejikan.ID, Species: nejikan.Name, ScientificName: nejikan.ScientificName, Status: "active",
	}
	sprayed = app.ApplicationView{
		ID: uuid.New(), AppliedOn: "2026-11-28", Method: "spray", Notes: "Evening,\nno wind.",
		Products: app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo", Brand: "Compo", Type: "fungicide", Dose: "5 ml/L"}},
		Species:  []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}, {ID: kotobuki.ID, Name: kotobuki.Name}},
		Trees:    []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}, {ID: smallPomegranate.ID, Name: smallPomegranate.Name}},
	}
	watered = app.ApplicationView{
		ID: uuid.New(), AppliedOn: "2026-10-03", Method: "fertigation",
		Recipe: &app.RecipeView{
			WaterLitres: 10, MixMl: 60, MaxRate: 6, WaterMl: 40, Items: []app.RecipeItemView{{Name: "Bio-Rend", Amount: 20, Unit: "ml"}, {Name: "Duaxo", Amount: 2.5, Unit: "g"}},
		},
		Products: app.ProductDoses{
			{ID: bioRend.ID, Name: "Bio-Rend", Brand: "Massó", Type: "fertilizer", Dose: "2 ml/L"},
			{ID: duaxo.ID, Name: "Duaxo", Brand: "Compo", Type: "fungicide"},
		},
		Species: []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}}, Trees: []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}},
	}
)

func withApplications(o *envOptions) {
	withTrees(o)
	o.trees = append(o.trees, smallPomegranate)
	o.products = productCatalog
	o.applications = []app.ApplicationView{sprayed, watered}
}

func applicationPath(id uuid.UUID, suffix string) string {
	return "/applications/" + id.String() + suffix
}

func todayIn(t *testing.T, timezone string) string {
	t.Helper()
	loc, err := time.LoadLocation(timezone)
	require.NoError(t, err)
	return time.Now().In(loc).Format(time.DateOnly)
}

func TestHandler_ApplicationsPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given applications of two months,
	when the page is requested without filters,
	then it groups them by month and shows the products, species and trees`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.get(t, "/applications?saved=logged", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha apuntat l&#39;aplicació.")
		require.Contains(t, resp.Body, `<h2 id="month-2026-11">Novembre de 2026</h2>`)
		require.Contains(t, resp.Body, `<h2 id="month-2026-10">Octubre de 2026</h2>`)
		require.Less(t, strings.Index(resp.Body, "month-2026-11"), strings.Index(resp.Body, "month-2026-10"))
		require.Contains(t, resp.Body, `<a class="bk-application-title" href="`+applicationPath(sprayed.ID, "")+`">Duaxo <span class="bk-product-meta">Compo</span></a>`)
		require.Contains(t, resp.Body, `<time datetime="2026-11-28">28/11/2026</time>`)
		require.Contains(t, resp.Body, "Fungicida")
		require.Contains(t, resp.Body, "Polvorització")
		require.Contains(t, resp.Body, "· 5 ml/L")
		require.Contains(t, resp.Body, `href="`+applicationPath(watered.ID, "")+`">Bio-Rend <span class="bk-product-meta">Massó</span> + `+
			`Duaxo <span class="bk-product-meta">Compo</span></a>`)
		require.Contains(t, resp.Body, `<ul class="bk-application-products"><li>Bio-Rend · 2 ml/L</li><li>Duaxo</li></ul>`)
		require.Contains(t, resp.Body, "Adob")
		require.Contains(t, resp.Body, "Rec automatitzat")
		require.Contains(t, resp.Body, "Barreja per a la bomba: 60 ml per a 10 L de rec")
		require.Contains(t, resp.Body, "<li>Bio-Rend: <strong>20 ml</strong></li><li>Duaxo: <strong>2,5 g</strong></li><li>Aigua: <strong>40 ml</strong></li>")
		require.Contains(t, resp.Body, html.EscapeString(nejikan.Name+", "+kotobuki.Name))
		require.Contains(t, resp.Body, "Arbres (2)")
		require.Contains(t, resp.Body, `<a href="/trees/`+smallPomegranate.ID.String()+`">Magraner petit</a>`)
		require.Contains(t, resp.Body, "Evening,\nno wind.")
		require.Contains(t, resp.Body, "2 registres")
		require.Contains(t, resp.Body, `<details class="bk-panel bk-filters">`)
		require.Contains(t, resp.Body, `<a class="bk-nav-item active" href="/applications" aria-current="page">`)
		require.Contains(t, resp.Body, `<a class="bk-tab bk-tab-history active" href="/applications" aria-current="page">`)
		require.Contains(t, resp.Body, `<strong>Historial: el que ja has fet</strong>`)
		query, ok := e.queriesOf(app.ListApplicationsQueryName)[0].(app.ListApplicationsQuery)
		require.True(t, ok)
		require.Equal(t, app.ListApplicationsQuery{OwnerID: e.user.ID, Locale: "ca"}, query)
	})

	t.Run(`Given filters in the address,
	when the page is requested,
	then it passes the valid ones to the query and keeps them in the form`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)
		params := url.Values{
			"from": {"2026-10-01"}, "to": {"2026-11-30"}, "type": {"fungicide"}, "product": {duaxo.ID.String()}, "tree": {balconyPomegranate.ID.String()},
		}

		resp := e.get(t, "/applications?"+params.Encode(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<details class="bk-panel bk-filters" open>`)
		require.Contains(t, resp.Body, `name="from" value="2026-10-01"`)
		require.Contains(t, resp.Body, `<option value="fungicide" selected>Fungicides</option>`)
		require.Contains(t, resp.Body, `<option value="`+duaxo.ID.String()+`" selected>Duaxo (Compo)</option>`)
		require.Contains(t, resp.Body, `<option value="`+balconyPomegranate.ID.String()+`" selected>Magraner del balcó</option>`)
		require.Contains(t, resp.Body, `href="/applications">Treu els filtres</a>`)
		query, ok := e.queriesOf(app.ListApplicationsQueryName)[0].(app.ListApplicationsQuery)
		require.True(t, ok)
		require.Equal(t, app.ListApplicationsQuery{
			OwnerID: e.user.ID, Locale: "ca", From: "2026-10-01", To: "2026-11-30", Type: "fungicide", ProductID: duaxo.ID, TreeID: balconyPomegranate.ID,
		}, query)
	})

	t.Run(`Given invalid filters,
	when the page is requested,
	then it ignores them`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.get(t, "/applications?from=yesterday&to=2026-02-30&type=poison&product=nope&tree=nope", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotContains(t, resp.Body, "bk-filters\" open")
		query, ok := e.queriesOf(app.ListApplicationsQueryName)[0].(app.ListApplicationsQuery)
		require.True(t, ok)
		require.Equal(t, app.ListApplicationsQuery{OwnerID: e.user.ID, Locale: "ca"}, query)
	})

	t.Run(`Given no applications,
	when the page is requested with and without filters,
	then it explains that there are none`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		require.Contains(t, e.get(t, "/applications", true).Body, "Encara no has apuntat cap aplicació ni cap treball.")
		require.Contains(t, e.get(t, "/applications?type=fertilizer", true).Body, "Res no coincideix amb els filtres.")
	})

	t.Run(`Given a failing query,
	when the page is requested,
	then it answers Internal Server Error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.queryErr = errTest })

		require.Equal(t, http.StatusInternalServerError, e.get(t, "/applications", true).StatusCode)
	})

	t.Run(`Given no session,
	when the page is requested,
	then it redirects to the login`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withApplications).get(t, "/applications", false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/login?next=%2Fapplications", resp.Header.Get("Location"))
	})
}

func TestHandler_NewApplicationForm(t *testing.T) {
	t.Parallel()
	t.Run(`Given trees of two species, one of them dead, and products,
	when the form is requested with a product and a species,
	then it offers only the species with active trees and preselects them`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.get(t, "/applications/new?product="+bioRend.ID.String()+"&species="+nejikan.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<h1>Apunta una aplicació</h1>`)
		today := todayIn(t, e.user.Timezone)
		require.Contains(t, resp.Body, `name="applied_on" value="`+today+`" required>`)
		require.Contains(t, resp.Body, `<optgroup label="Els meus productes">`)
		require.Contains(t, resp.Body, `<option value="`+duaxo.ID.String()+`" data-dose="5 ml/L" data-methods="spray">Duaxo (Compo)</option>`)
		require.Contains(t, resp.Body, `<option value="`+bioRend.ID.String()+`" data-dose="4 ml/L" data-methods="spray watering" selected>Bio-Rend (Massó)</option>`)
		require.Contains(t, resp.Body, `<option value="`+nettle.ID.String()+`" data-dose="1:10" data-methods="spray">Purí d&#39;ortiga</option>`)
		require.Less(t, strings.Index(resp.Body, "Els meus productes"), strings.Index(resp.Body, "Bio-Rend (Massó)"))
		require.Contains(t, resp.Body, `id="species-`+nejikan.ID.String()+`" value="`+nejikan.ID.String()+`" checked>`)
		require.Contains(t, resp.Body, "Arbres (2): Magraner del balcó, Magraner petit")
		require.NotContains(t, resp.Body, `id="species-`+kotobuki.ID.String()+`"`)
		require.NotContains(t, resp.Body, "data-check-all")
		require.Contains(t, resp.Body, `data-dose-hint="Dosi del producte: %s"`)
		require.Contains(t, resp.Body, `<option value="watering">Reg</option>`)
		require.Contains(t, resp.Body, `<option value="fertigation">Rec automatitzat</option>`)
		require.Contains(t, resp.Body, `<fieldset class="bk-dosing" data-dosing hidden>`)
		require.Contains(t, resp.Body, `id="dosing-water_litres" name="water_litres" value="10"`)
		require.Contains(t, resp.Body, `id="dosing-mix_ml" name="mix_ml" value="60"`)
		require.NotContains(t, resp.Body, "/delete")
	})

	t.Run(`Given active trees of two species,
	when the forms are requested,
	then they offer a checkbox to choose every tree at once`, func(t *testing.T) {
		t.Parallel()
		livingPine := deadPine
		livingPine.ID, livingPine.Status = uuid.New(), "active"
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.trees = append(o.trees, livingPine)
		})

		for _, path := range []string{"/applications/new", "/schedules/new"} {
			resp := e.get(t, path, true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			require.Contains(t, resp.Body, `<div class="form-check bk-species-all" data-check-all hidden>`)
			require.Contains(t, resp.Body, `<input class="form-check-input" type="checkbox" id="species-all">`)
			require.Contains(t, resp.Body, `<label class="form-check-label" for="species-all">Tots els arbres</label>`)
			require.Contains(t, resp.Body, `id="species-`+kotobuki.ID.String()+`"`)
		}
	})

	t.Run(`Given no active trees,
	when the form is requested,
	then it explains that a tree is needed`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.trees = []app.TreeView{deadPine} })

		resp := e.get(t, "/applications/new", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "No tens cap arbre actiu.")
	})

	t.Run(`Given a failing query,
	when the form is requested,
	then it answers Internal Server Error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.queryErr = errTest })

		require.Equal(t, http.StatusInternalServerError, e.get(t, "/applications/new", true).StatusCode)
	})
}

var formProducts = []app.ProductDoseInput{{ProductID: duaxo.ID, Dose: "5 ml/L"}, {ProductID: bioRend.ID}}

func validApplicationForm() url.Values {
	return url.Values{
		"applied_on": {"2026-11-29"}, "product": {duaxo.ID.String(), "", bioRend.ID.String()}, "method": {"spray"}, "dose": {"5 ml/L", " ", ""},
		"notes":   {"Evening."},
		"species": {nejikan.ID.String(), kotobuki.ID.String(), "nope"},
	}
}

func TestHandler_LogApplication(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when it is submitted,
	then it logs the application and goes back to the list`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.post(t, "/applications/new", validApplicationForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/applications?saved=logged", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.LogApplicationCmdName)[0].(app.LogApplicationCmd)
		require.True(t, ok)
		require.NotEqual(t, uuid.Nil, cmd.ID)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, app.ApplicationInput{Products: formProducts, AppliedOn: "2026-11-29", Method: "spray", Notes: "Evening."}, cmd.Input)
		require.Equal(t, []uuid.UUID{nejikan.ID, kotobuki.ID}, cmd.SpeciesIDs)
		require.WithinDuration(t, time.Now(), cmd.At, time.Minute)
	})

	tests := map[string]struct {
		err     error
		message string
	}{
		"no product":      {care.ErrInvalidProduct, "Tria un producte."},
		"an invalid date": {care.ErrInvalidAppliedOn, "Posa una data vàlida."},
		"no method":       {care.ErrInvalidMethod, "Tria el mètode d&#39;aplicació."},
		"a long dose":     {care.ErrInvalidDose, "La dosi no pot tenir més de 80 caràcters."},
		"long notes":      {care.ErrInvalidNotes, "Les notes no poden tenir més de 1.000 caràcters."},
		"no species":      {care.ErrInvalidSpecies, "Tria com a mínim una espècie."},
		"a dose range":    {care.ErrInvalidRate, "cada producte necessita una dosi amb una sola xifra"},
		"no dosing":       {care.ErrInvalidDosing, "Posa els litres d&#39;aigua del rec"},
		"too much product": {
			care.TooConcentratedError{Rate: 12, MaxRate: 6}, "No hi cap: amb aquesta bomba cada litre de rec rep 6 ml de barreja i les dosis sumen 12 ml/L.",
		},
		"products that fit one by one": {
			care.TooConcentratedError{Rate: 8.5, MaxRate: 6, Separately: true}, "Barrejats no hi caben: cada litre de rec rep 6 ml de barreja i les dosis sumen 8,5 ml/L.",
		},
		"no active trees": {care.ErrNoTrees, "Les espècies triades no tenen cap arbre actiu."},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when the form is submitted,
		then it shows the form again with the error and the values`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withApplications(o)
				o.commandErrs[app.LogApplicationCmdName] = tt.err
			})

			resp := e.post(t, "/applications/new", validApplicationForm(), true)

			require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			require.Contains(t, resp.Body, tt.message)
			require.Contains(t, resp.Body, `name="applied_on" value="2026-11-29"`)
			require.Contains(t, resp.Body, `value="`+duaxo.ID.String()+`" data-dose="5 ml/L" data-methods="spray" selected>`)
			require.Contains(t, resp.Body, `id="product-1" name="product" aria-describedby="product-dose-1">`)
			require.Contains(t, resp.Body, `value="`+bioRend.ID.String()+`" data-dose="4 ml/L" data-methods="spray watering" selected>`)
			require.Contains(t, resp.Body, `id="dose-0" name="dose" value="5 ml/L"`)
			require.NotContains(t, resp.Body, `id="product-2"`)
			require.Contains(t, resp.Body, `<option value="spray" selected>`)
			require.Contains(t, resp.Body, `value="`+nejikan.ID.String()+`" checked>`)
			require.Contains(t, resp.Body, ">Evening.</textarea>")
		})
	}

	t.Run(`Given an unexpected failure,
	when the form is submitted,
	then it answers Internal Server Error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.commandErrs[app.LogApplicationCmdName] = errTest
		})

		require.Equal(t, http.StatusInternalServerError, e.post(t, "/applications/new", validApplicationForm(), true).StatusCode)
	})
}

func TestHandler_ApplicationPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given an application,
	when its page is requested after saving it,
	then it shows the editable details and the fixed species and trees`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.get(t, applicationPath(sprayed.ID, "?saved=updated"), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h1>Aplicació</h1>")
		require.Contains(t, resp.Body, "S&#39;ha desat l&#39;aplicació.")
		require.Contains(t, resp.Body, `action="`+applicationPath(sprayed.ID, "")+`"`)
		require.Contains(t, resp.Body, `name="applied_on" value="2026-11-28"`)
		require.Contains(t, resp.Body, `value="`+duaxo.ID.String()+`" data-dose="5 ml/L" data-methods="spray" selected>`)
		require.Contains(t, resp.Body, `name="dose" value="5 ml/L"`)
		require.Contains(t, resp.Body, "Aplicada a")
		require.Contains(t, resp.Body, html.EscapeString(nejikan.Name+", "+kotobuki.Name))
		require.Contains(t, resp.Body, `value="`+balconyPomegranate.ID.String()+`" checked>`)
		require.NotContains(t, resp.Body, `name="species"`)
		require.Contains(t, resp.Body, `action="`+applicationPath(sprayed.ID, "/delete")+`"`)
		query, ok := e.queriesOf(app.FindApplicationQueryName)[0].(app.FindApplicationQuery)
		require.True(t, ok)
		require.Equal(t, app.FindApplicationQuery{ID: sprayed.ID, OwnerID: e.user.ID, Locale: "ca"}, query)
	})

	t.Run(`Given an application whose trees were deleted,
	when its page is requested,
	then it says so`, func(t *testing.T) {
		t.Parallel()
		orphan := watered
		orphan.Trees = nil
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.applications = []app.ApplicationView{orphan}
		})

		require.Contains(t, e.get(t, applicationPath(orphan.ID, ""), true).Body, "Cap arbre: s&#39;han esborrat.")
	})

	for _, path := range []string{applicationPath(uuid.New(), ""), "/applications/nope"} {
		t.Run(`Given an unknown application,
		when its page is requested,
		then it answers Not Found`, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, http.StatusNotFound, newEnv(t, withApplications).get(t, path, true).StatusCode)
		})
	}

	t.Run(`Given a failing query,
	when the page is requested,
	then it answers Internal Server Error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.queryErr = errTest })

		require.Equal(t, http.StatusInternalServerError, e.get(t, applicationPath(sprayed.ID, ""), true).StatusCode)
	})
}

func TestHandler_LogFertigation(t *testing.T) {
	t.Parallel()
	t.Run(`Given an automated watering,
	when the form is submitted,
	then it sends the dosing with the application`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)
		form := validApplicationForm()
		form.Set("method", "fertigation")
		form.Set("water_litres", "9,5")
		form.Set("mix_ml", "50")

		resp := e.post(t, "/applications/new", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.LogApplicationCmdName)[0].(app.LogApplicationCmd)
		require.True(t, ok)
		require.Equal(t, "fertigation", cmd.Input.Method)
		require.Equal(t, app.DosingInput{WaterLitres: "9,5", MixMl: "50"}, cmd.Input.Dosing)
	})

	t.Run(`Given an automated watering that is logged,
	when it is shown,
	then the form has its dosing and the recipe`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.get(t, applicationPath(watered.ID, ""), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<option value="fertigation" selected>Rec automatitzat</option>`)
		require.Contains(t, resp.Body, `<fieldset class="bk-dosing" data-dosing>`)
		require.Contains(t, resp.Body, `name="water_litres" value="10"`)
	})
}

func TestHandler_UpdateApplication(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when an application is updated,
	then it saves it and shows it again`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		resp := e.post(t, applicationPath(sprayed.ID, ""), validApplicationForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, applicationPath(sprayed.ID, "?saved=updated"), resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateApplicationCmdName)[0].(app.UpdateApplicationCmd)
		require.True(t, ok)
		require.Equal(t, sprayed.ID, cmd.ID)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, app.ApplicationInput{Products: formProducts, AppliedOn: "2026-11-29", Method: "spray", Notes: "Evening."}, cmd.Input)
		require.Nil(t, cmd.TreeIDs)
	})

	t.Run(`Given a form with some of the trees ticked,
	when an application is updated,
	then it sends the ticked trees`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)
		form := validApplicationForm()
		form.Set("trees_listed", "true")
		form["trees"] = []string{balconyPomegranate.ID.String()}

		resp := e.post(t, applicationPath(sprayed.ID, ""), form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.UpdateApplicationCmdName)[0].(app.UpdateApplicationCmd)
		require.True(t, ok)
		require.Equal(t, []uuid.UUID{balconyPomegranate.ID}, cmd.TreeIDs)
	})

	t.Run(`Given a form with no tree ticked,
	when the command rejects it,
	then it shows the form with the error and the trees unticked`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.commandErrs[app.UpdateApplicationCmdName] = care.ErrInvalidTrees
		})
		form := validApplicationForm()
		form.Set("trees_listed", "true")

		resp := e.post(t, applicationPath(sprayed.ID, ""), form, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Deixa marcat com a mínim un dels arbres de la llista.")
		require.Contains(t, resp.Body, `value="`+balconyPomegranate.ID.String()+`">`)
		cmd, ok := e.commandsOf(app.UpdateApplicationCmdName)[0].(app.UpdateApplicationCmd)
		require.True(t, ok)
		require.Equal(t, []uuid.UUID{}, cmd.TreeIDs)
	})

	t.Run(`Given an invalid date,
	when an application is updated,
	then it shows the form with the error and the stored trees`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.commandErrs[app.UpdateApplicationCmdName] = care.ErrInvalidAppliedOn
		})

		resp := e.post(t, applicationPath(sprayed.ID, ""), validApplicationForm(), true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Posa una data vàlida")
		require.Contains(t, resp.Body, `name="applied_on" value="2026-11-29"`)
		require.Contains(t, resp.Body, "Magraner petit")
	})

	t.Run(`Given an application deleted meanwhile,
	when it is updated,
	then it answers Not Found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.commandErrs[app.UpdateApplicationCmdName] = care.ErrNotFound
		})

		require.Equal(t, http.StatusNotFound, e.post(t, applicationPath(sprayed.ID, ""), validApplicationForm(), true).StatusCode)
	})

	t.Run(`Given an unknown application,
	when it is updated,
	then it answers Not Found without running the command`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		require.Equal(t, http.StatusNotFound, e.post(t, applicationPath(uuid.New(), ""), validApplicationForm(), true).StatusCode)
		require.Empty(t, e.commandsOf(app.UpdateApplicationCmdName))
	})
}

func TestHandler_DeleteApplication(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		err              error
		expectedStatus   int
		expectedLocation string
	}{
		{
			name: "an application of the user", path: applicationPath(sprayed.ID, "/delete"),
			expectedStatus: http.StatusSeeOther, expectedLocation: "/applications?saved=deleted",
		},
		{name: "an unknown application", path: applicationPath(sprayed.ID, "/delete"), err: care.ErrNotFound, expectedStatus: http.StatusNotFound},
		{name: "an invalid id", path: "/applications/nope/delete", expectedStatus: http.StatusNotFound},
		{name: "an unexpected failure", path: applicationPath(sprayed.ID, "/delete"), err: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is deleted,
		then it answers the expected result`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withApplications(o)
				o.commandErrs[app.DeleteApplicationCmdName] = tt.err
			})

			resp := e.post(t, tt.path, url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
		})
	}
}

func TestHandler_TreePageApplications(t *testing.T) {
	t.Parallel()
	t.Run(`Given an active tree with more applications than the page shows,
	when its page is requested,
	then it shows the latest ones, a link to all of them and a prefilled link to log a new one`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.applications = []app.ApplicationView{sprayed, watered, sprayed, watered, sprayed, watered, sprayed, watered, sprayed, watered, sprayed, watered}
		})

		resp := e.get(t, treePath(""), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `Historial <span class="bk-count">12</span>`)
		require.Equal(t, 10, strings.Count(resp.Body, `class="bk-panel bk-application bk-application-done"`))
		require.Contains(t, resp.Body, `href="/applications?tree=`+balconyPomegranate.ID.String()+`">Mostra-ho tot (12)`)
		require.Contains(t, resp.Body, `href="/applications/new?species=`+nejikan.ID.String()+`"`)
		query, ok := e.queriesOf(app.ListApplicationsQueryName)[0].(app.ListApplicationsQuery)
		require.True(t, ok)
		require.Equal(t, app.ListApplicationsQuery{OwnerID: e.user.ID, Locale: "ca", TreeID: balconyPomegranate.ID}, query)
	})

	t.Run(`Given a dead tree without applications,
	when its page is requested,
	then it says there are none and does not offer to log one`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, "/trees/"+deadPine.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no hi ha res a l&#39;historial d&#39;aquest arbre.")
		require.NotContains(t, resp.Body, "/applications/new")
		require.NotContains(t, resp.Body, "Mostra-ho tot")
	})
}

func TestHandler_ProductPageApplications(t *testing.T) {
	t.Parallel()
	t.Run(`Given a product,
	when its page is requested,
	then it links to log an application and to its applications`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withProducts(false)).get(t, "/products/"+bioRend.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/applications/new?product=`+bioRend.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/applications?product=`+bioRend.ID.String()+`"`)
	})
}
