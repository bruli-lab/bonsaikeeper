package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	powderyMildew = app.ProblemView{
		ID: uuid.New(), Name: "Oïdi", Catalan: "Oïdi", English: "Powdery mildew", Kind: "fungus",
		Signs: "White powder on the leaves.", Advice: "Sulphur in spring.", Catalog: true,
	}
	ownProblem = app.ProblemView{
		ID: uuid.New(), Name: "Taques del balcó", Catalan: "Taques del balcó", English: "Balcony spots", Kind: "abiotic", Editable: true,
	}
	openCase = app.CaseView{
		ID: uuid.New(), NoticedOn: "2026-11-28", Symptoms: "White spots.", Parts: []string{"leaves"}, Open: true, Days: 4,
		Trees:        []app.CaseTreeView{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name, Species: balconyPomegranate.Species, Active: true}},
		Diagnosis:    app.DiagnosisView{Kind: "fungus", ProblemID: powderyMildew.ID, Problem: "Oïdi", Certainty: "suspected"},
		Observations: []app.ObservationView{{ID: uuid.New(), On: "2026-11-30", Trend: "better", Notes: "Less powder."}},
		Photos:       []app.PhotoView{{ID: uuid.New(), TreeID: balconyPomegranate.ID, TakenOn: "2026-11-29", ThumbWidth: 320, ThumbHeight: 240}},
	}
	closedCase = app.CaseView{
		ID: uuid.New(), NoticedOn: "2026-06-01", ClosedOn: "2026-07-01", Lessons: "Copper worked.", Days: 30,
		Trees:     []app.CaseTreeView{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name, Result: "cured"}},
		Diagnosis: app.DiagnosisView{Kind: "pest", Problem: "Pugó negre", Certainty: "confirmed"},
	}
)

func withHealth(o *envOptions) {
	withTrees(o)
	o.cases = []app.CaseView{openCase, closedCase}
	o.problems = []app.ProblemView{powderyMildew, ownProblem}
}

func TestHandler_HealthPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given open and closed cases,
	when the health page is requested,
	then it lists the open ones first and then the closed ones`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.get(t, "/health?saved=opened", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/health" aria-current="page"`)
		require.Contains(t, resp.Body, "S&#39;ha obert el cas.")
		require.Contains(t, resp.Body, "4 dies obert")
		require.Contains(t, resp.Body, "Tancat el 01/07/2026")
		require.Contains(t, resp.Body, `<span class="bk-result bk-result-cured">Curat</span>`)
		require.Less(t, strings.Index(resp.Body, "/health/"+openCase.ID.String()), strings.Index(resp.Body, "/health/"+closedCase.ID.String()))
	})

	t.Run(`Given no cases,
	when the health page is requested,
	then it says every tree is fine`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, "/health", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Cap cas obert.")
	})

	t.Run(`Given a tree filter,
	when the health page is requested,
	then it asks only for the cases of that tree`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.get(t, "/health?tree="+deadPine.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		query, ok := e.queriesOf(app.ListCasesQueryName)[0].(app.ListCasesQuery)
		require.True(t, ok)
		require.Equal(t, deadPine.ID, query.TreeID)
		require.Equal(t, e.user.ID, query.OwnerID)
		require.Contains(t, resp.Body, `href="/health/new?tree=`+deadPine.ID.String()+`"`)
	})

	t.Run(`Given a failing query,
	when the health page is requested,
	then it shows the error page`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)
		e.queries.HandleFunc = failingSpeciesQueries(e)

		resp := e.get(t, "/health", true)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestHandler_OpenCase(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree in the query string,
	when the new case form is requested,
	then that tree is ticked, dead trees are left out and today is the default date`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/new?tree="+balconyPomegranate.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `value="`+balconyPomegranate.ID.String()+`" checked>`)
		require.NotContains(t, resp.Body, deadPine.ID.String())
		require.Contains(t, resp.Body, `<option value="`+powderyMildew.ID.String()+`">Oïdi</option>`)
		require.Contains(t, resp.Body, `name="certainty" id="case-certainty-suspected" value="suspected" checked`)
	})

	t.Run(`Given a valid form,
	when it is submitted,
	then it opens the case with the trees, parts and diagnosis and shows it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)
		form := url.Values{
			"trees": {balconyPomegranate.ID.String()}, "noticed_on": {"2026-11-28"}, "symptoms": {"White spots."},
			"parts": {"leaves", "shoots"}, "problem": {powderyMildew.ID.String()}, "kind": {"unknown"}, "certainty": {"confirmed"},
		}

		resp := e.post(t, "/health/new", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.OpenCaseCmdName)[0].(app.OpenCaseCmd)
		require.True(t, ok)
		require.Equal(t, "/health/"+cmd.ID.String()+"?saved=opened", resp.Header.Get("Location"))
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, app.CaseInput{
			TreeIDs: []uuid.UUID{balconyPomegranate.ID}, NoticedOn: "2026-11-28", Symptoms: "White spots.", Parts: []string{"leaves", "shoots"},
			Diagnosis: app.DiagnosisInput{Kind: "unknown", ProblemID: powderyMildew.ID, Certainty: "confirmed"},
		}, cmd.Input)
	})

	t.Run(`Given no tree,
	when the form is submitted,
	then it shows the form again with the error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.OpenCaseCmdName] = health.ErrInvalidTrees
		})

		resp := e.post(t, "/health/new", url.Values{"trees": {"nope"}, "symptoms": {"Spots"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Tria almenys un dels teus arbres.")
		require.Contains(t, resp.Body, ">Spots</textarea>")
		cmd, ok := e.commandsOf(app.OpenCaseCmdName)[0].(app.OpenCaseCmd)
		require.True(t, ok)
		require.Equal(t, []uuid.UUID{uuid.Nil}, cmd.Input.TreeIDs)
	})
}

func TestHandler_CasePage(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case,
	when its page is requested,
	then it shows the facts, photos, follow-up and the forms to change it`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/"+openCase.ID.String()+"?saved=observed", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha afegit el seguiment.")
		require.Contains(t, resp.Body, "<h1>Oïdi</h1>")
		require.Contains(t, resp.Body, `href="/problems/`+powderyMildew.ID.String()+`"`)
		require.Contains(t, resp.Body, `action="/trees/`+balconyPomegranate.ID.String()+`/photos?case=`+openCase.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/trees/`+balconyPomegranate.ID.String()+`/photos/`+openCase.Photos[0].ID.String()+`"`)
		require.Contains(t, resp.Body, `<span class="bk-trend bk-trend-better">Millor</span>`)
		require.Contains(t, resp.Body, `action="/health/`+openCase.ID.String()+`/observations/`+openCase.Observations[0].ID.String()+`/delete"`)
		require.Contains(t, resp.Body, `name="result-`+balconyPomegranate.ID.String()+`"`)
		require.Contains(t, resp.Body, `action="/health/`+openCase.ID.String()+`/diagnose#diagnosis"`)
		require.NotContains(t, resp.Body, "/reopen")
	})

	t.Run(`Given a closed case,
	when its page is requested,
	then it shows the lessons and offers to reopen it, not to change it`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/"+closedCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Copper worked.")
		require.Contains(t, resp.Body, `action="/health/`+closedCase.ID.String()+`/reopen"`)
		require.NotContains(t, resp.Body, "/close#close")
		require.NotContains(t, resp.Body, "data-upload")
		require.NotContains(t, resp.Body, "/edit")
	})

	t.Run(`Given an unknown case,
	when its page is requested,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/"+uuid.NewString(), true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestHandler_CaseActions(t *testing.T) {
	t.Parallel()
	casePath := "/health/" + openCase.ID.String()
	t.Run(`Given a follow-up,
	when it is submitted,
	then it is added to the case`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.post(t, casePath+"/observations", url.Values{"on": {"2026-12-01"}, "trend": {"same"}, "notes": {"Sprayed."}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, casePath+"?saved=observed", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.AddObservationCmdName)[0].(app.AddObservationCmd)
		require.True(t, ok)
		require.Equal(t, openCase.ID, cmd.CaseID)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, "same", cmd.Trend)
		require.Equal(t, "Sprayed.", cmd.Notes)
	})

	t.Run(`Given an empty follow-up,
	when it is submitted,
	then the case page shows the error next to the form`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.AddObservationCmdName] = health.ErrEmptyObservation
		})

		resp := e.post(t, casePath+"/observations", url.Values{"on": {"2026-12-01"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Escriu alguna nota o marca l&#39;evolució.")
	})

	t.Run(`Given a new diagnosis,
	when it is submitted,
	then the case is diagnosed again`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.post(t, casePath+"/diagnose", url.Values{"problem_name": {"Rust"}, "kind": {"fungus"}, "certainty": {"confirmed"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, casePath+"?saved=diagnosed", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.DiagnoseCaseCmdName)[0].(app.DiagnoseCaseCmd)
		require.True(t, ok)
		require.Equal(t, app.DiagnosisInput{Kind: "fungus", ProblemName: "Rust", Certainty: "confirmed"}, cmd.Diagnosis)
	})

	t.Run(`Given a result for every tree,
	when the case is closed,
	then the results and lessons are sent`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)
		form := url.Values{"closed_on": {"2026-12-01"}, "result-" + balconyPomegranate.ID.String(): {"cured"}, "result-nope": {"lost"}, "lessons": {"Sulphur."}}

		resp := e.post(t, casePath+"/close", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, casePath+"?saved=closed", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.CloseCaseCmdName)[0].(app.CloseCaseCmd)
		require.True(t, ok)
		require.Equal(t, map[uuid.UUID]string{balconyPomegranate.ID: "cured"}, cmd.Results)
		require.Equal(t, "Sulphur.", cmd.Lessons)
	})

	t.Run(`Given a missing result,
	when the case is closed,
	then the close form opens again with the error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.CloseCaseCmdName] = health.ErrMissingResult
		})

		resp := e.post(t, casePath+"/close", url.Values{"closed_on": {"2026-12-01"}, "lessons": {"Sulphur."}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Tria el resultat de cada arbre.")
		require.Contains(t, resp.Body, `id="close" open`)
		require.Contains(t, resp.Body, ">Sulphur.</textarea>")
	})

	t.Run(`Given a closed case,
	when it is reopened,
	then it goes back to the case`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.post(t, "/health/"+closedCase.ID.String()+"/reopen", nil, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/health/"+closedCase.ID.String()+"?saved=reopened", resp.Header.Get("Location"))
		require.Len(t, e.commandsOf(app.ReopenCaseCmdName), 1)
	})

	t.Run(`Given a case that is already closed,
	when it is closed again,
	then it just goes back to the case`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.CloseCaseCmdName] = health.ErrCaseClosed
		})

		resp := e.post(t, casePath+"/close", url.Values{}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, casePath, resp.Header.Get("Location"))
	})

	t.Run(`Given an observation of another case,
	when it is deleted,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.DeleteObservationCmdName] = health.ErrObservationNotFound
		})

		resp := e.post(t, casePath+"/observations/"+uuid.NewString()+"/delete", nil, true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run(`Given a case,
	when it is deleted,
	then it goes back to the list`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.post(t, casePath+"/delete", nil, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/health?saved=deleted", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.DeleteCaseCmdName)[0].(app.DeleteCaseCmd)
		require.True(t, ok)
		require.Equal(t, openCase.ID, cmd.ID)
	})
}

func TestHandler_EditCase(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case,
	when its edit form is requested,
	then it is filled in without the diagnosis`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/"+openCase.ID.String()+"/edit", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `name="parts" id="part-leaves" value="leaves" checked`)
		require.Contains(t, resp.Body, ">White spots.</textarea>")
		require.NotContains(t, resp.Body, `name="certainty"`)
	})

	t.Run(`Given a closed case,
	when its edit form is requested,
	then it goes back to the case`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/"+closedCase.ID.String()+"/edit", true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	})

	t.Run(`Given a changed case,
	when it is saved,
	then the update is sent`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.post(t, "/health/"+openCase.ID.String()+"/edit", url.Values{"trees": {balconyPomegranate.ID.String()}, "noticed_on": {"2026-11-27"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.UpdateCaseCmdName)[0].(app.UpdateCaseCmd)
		require.True(t, ok)
		require.Equal(t, "2026-11-27", cmd.Input.NoticedOn)
	})
}

func TestHandler_TreePageCases(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree with an open and a closed case,
	when its page is requested,
	then it shows the open one on top, the closed one in its history and a button for a new problem`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.photos = []app.PhotoView{{ID: uuid.New(), TreeID: balconyPomegranate.ID, CaseID: openCase.ID, TakenOn: "2026-11-29"}}
		})

		resp := e.get(t, "/trees/"+balconyPomegranate.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/health/new?tree=`+balconyPomegranate.ID.String()+`"`)
		require.Contains(t, resp.Body, "Historial de salut")
		require.Contains(t, resp.Body, `<span class="bk-photo-case">`)
		require.Less(t, strings.Index(resp.Body, "/health/"+openCase.ID.String()), strings.Index(resp.Body, "/health/"+closedCase.ID.String()))
	})

	t.Run(`Given open cases,
	when the dashboard is requested,
	then it says how many there are`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Tens 1 casos de salut oberts")
	})
}

func TestHandler_Problems(t *testing.T) {
	t.Parallel()
	t.Run(`Given catalogue and own problems,
	when the problems page is requested,
	then it groups them by kind`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/problems?saved=deleted", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h2>Fong</h2>")
		require.Contains(t, resp.Body, "<h2>No biòtic</h2>")
		require.NotContains(t, resp.Body, "<h2>Plaga</h2>")
		require.Contains(t, resp.Body, "S&#39;ha esborrat el problema.")
		require.NotContains(t, resp.Body, "/problems/new?catalog=1")
	})

	t.Run(`Given a catalogue problem,
	when its page is requested,
	then it shows how to recognise it and what to do, without editing`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/problems/"+powderyMildew.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "White powder on the leaves.")
		require.Contains(t, resp.Body, "Sulphur in spring.")
		require.NotContains(t, resp.Body, "/edit")
	})

	t.Run(`Given an admin,
	when a catalogue problem is created,
	then it is created in the catalogue`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.admin = true
		})
		form := url.Values{
			"scope": {"catalog"}, "name_ca": {"Roia"}, "name_en": {"Rust"}, "kind": {"fungus"},
			"signs_ca": {"Pústules"}, "signs_en": {"Pustules"}, "advice_ca": {"Coure"}, "advice_en": {"Copper"},
		}

		resp := e.post(t, "/problems/new", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.CreateProblemCmdName)[0].(app.CreateProblemCmd)
		require.True(t, ok)
		require.Equal(t, "/problems/"+cmd.ID.String()+"?saved=created", resp.Header.Get("Location"))
		require.True(t, cmd.Catalog)
		require.Equal(t, app.ProblemInput{
			Catalan: "Roia", English: "Rust", Kind: "fungus", SignsCatalan: "Pústules", SignsEnglish: "Pustules", AdviceCatalan: "Coure", AdviceEnglish: "Copper",
		}, cmd.Input)
	})

	t.Run(`Given a name already in use,
	when a problem is created,
	then the form shows the error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.CreateProblemCmdName] = health.ErrProblemNameInUse
		})

		resp := e.post(t, "/problems/new", url.Values{"scope": {"catalog"}, "name_ca": {"Oïdi"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Ja hi ha un problema amb aquest nom.")
		require.Contains(t, resp.Body, `name="scope" value="private"`)
	})

	t.Run(`Given an own problem,
	when its edit form is requested and saved,
	then it is filled in and the update is sent`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		form := e.get(t, "/problems/"+ownProblem.ID.String()+"/edit", true)
		resp := e.post(t, "/problems/"+ownProblem.ID.String()+"/edit", url.Values{"name_ca": {"Taques"}, "kind": {"abiotic"}}, true)

		require.Equal(t, http.StatusOK, form.StatusCode)
		require.Contains(t, form.Body, `value="Balcony spots"`)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/problems/"+ownProblem.ID.String()+"?saved=updated", resp.Header.Get("Location"))
	})

	t.Run(`Given a catalogue problem and a member,
	when its edit form is requested,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/problems/"+powderyMildew.ID.String()+"/edit", true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run(`Given a problem used by a case,
	when it is deleted,
	then its page explains why it stays`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.DeleteProblemCmdName] = health.ErrProblemInUse
		})

		resp := e.post(t, "/problems/"+ownProblem.ID.String()+"/delete", nil, true)

		require.Equal(t, http.StatusConflict, resp.StatusCode)
		require.Contains(t, resp.Body, "No el pots esborrar: algun cas o alguna regla l&#39;utilitza.")
	})

	t.Run(`Given a problem of someone else,
	when it is deleted,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.DeleteProblemCmdName] = user.ErrForbidden
		})

		resp := e.post(t, "/problems/"+ownProblem.ID.String()+"/delete", nil, true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run(`Given a deletable problem,
	when it is deleted,
	then it goes back to the list`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.post(t, "/problems/"+ownProblem.ID.String()+"/delete", nil, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/problems?saved=deleted", resp.Header.Get("Location"))
	})
}

func TestHandler_UploadCasePhotos(t *testing.T) {
	t.Parallel()
	t.Run(`Given photos sent from a case page without JavaScript,
	when they are uploaded,
	then they are linked to the case and it goes back to the case`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withHealth)

		resp := e.postFiles(t, treePath("/photos?case="+openCase.ID.String()), []upload{photoFile("a.jpg")}, false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/health/"+openCase.ID.String()+"?saved=photos#photos", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UploadTreePhotoCmdName)[0].(app.UploadTreePhotoCmd)
		require.True(t, ok)
		require.Equal(t, openCase.ID, cmd.CaseID)
	})

	t.Run(`Given a case that does not include the tree,
	when the photos are uploaded by the upload script,
	then it answers with the error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.UploadTreePhotoCmdName] = health.ErrTreeNotInCase
		})

		resp := e.postFiles(t, treePath("/photos?case="+openCase.ID.String()), []upload{photoFile("a.jpg")}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Aquest arbre no forma part del cas.")
	})

	t.Run(`Given a case of someone else,
	when the photos are uploaded by the upload script,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withHealth(o)
			o.commandErrs[app.UploadTreePhotoCmdName] = health.ErrCaseNotFound
		})

		resp := e.postFiles(t, treePath("/photos?case="+uuid.NewString()), []upload{photoFile("a.jpg")}, true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}
