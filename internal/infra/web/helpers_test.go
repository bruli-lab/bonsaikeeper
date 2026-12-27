package web_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type envOptions struct {
	deletedTrees   []app.TreeView
	readiness      web.ReadinessChecker
	setupRequired  bool
	registration   bool
	reminders      bool
	diagnosis      bool
	backups        bool
	clientIPHeader string
	backup         app.BackupView
	copies         app.CopiesView
	copy           app.CopyContentView
	commandErrs    map[string]error
	queryErr       error
	admin          bool
	species        []app.SpeciesView
	products       []app.ProductView
	trees          []app.TreeView
	photos         []app.PhotoView
	files          map[uuid.UUID]string
	applications   []app.ApplicationView
	schedules      []app.ScheduleView
	calendar       []app.CalendarEntry
	dashboard      app.DashboardView
	cases          []app.CaseView
	problems       []app.ProblemView
	knowledge      app.KnowledgeView
	advice         app.CaseAdviceView
	works          []app.WorkView
	planned        []app.WorkView
	alerts         app.AlertsView
	alertCount     int
	templates      []app.WorkTemplateView
	memos          []app.MemoView
	doneMemos      []app.DoneMemoView
	plans          []app.FeedingPlanView
	rules          []app.RuleView
	ruleAdvice     app.ApplicationAdviceView
	replaced       []app.ReplacedScheduleView
	export         app.ExportView
	exportErr      error
	photoErrs      map[uuid.UUID]error
}

type env struct {
	handler  http.Handler
	commands *cqs.CommandHandlerMock
	queries  *cqs.QueryHandlerMock
	token    session.Token
	user     app.UserView
}

func newEnv(t *testing.T, change func(o *envOptions)) *env {
	t.Helper()
	opts := envOptions{
		readiness:   &ReadinessCheckerMock{PingFunc: func(context.Context) error { return nil }},
		commandErrs: map[string]error{},
	}
	if change != nil {
		change(&opts)
	}
	token, err := session.GenerateToken()
	require.NoError(t, err)
	e := &env{
		token: token,
		user: app.UserView{
			ID: uuid.New(), Email: "pau@example.com", Name: "Pau", Timezone: "Europe/Madrid", IsAdmin: opts.admin, NtfyTopic: "bonsai-pau", RemindersAt: "09:00",
			DosingWater: 10, DosingMix: 60, AlertThresholds: alert.DefaultThresholds(),
		},
	}
	e.commands = &cqs.CommandHandlerMock{HandleFunc: func(_ context.Context, cmd cqs.Command) ([]event.Event, error) {
		return nil, opts.commandErrs[cmd.Name()]
	}}
	e.queries = &cqs.QueryHandlerMock{HandleFunc: func(_ context.Context, query cqs.Query) (any, error) {
		if opts.queryErr != nil {
			return nil, opts.queryErr
		}
		switch q := query.(type) {
		case app.SetupRequiredQuery:
			return opts.setupRequired, nil
		case app.FindSessionUserQuery:
			if q.Token.Value() == e.token.Value() {
				return e.user, nil
			}
			return nil, app.ErrUnauthenticated
		}
		return opts.answer(query)
	}}
	bundle, err := i18n.NewBundle("ca")
	require.NoError(t, err)
	e.handler, err = web.NewHandler(&web.Options{
		Bundle:              bundle,
		Readiness:           opts.readiness,
		Commands:            e.commands,
		Queries:             e.queries,
		CookieSecure:        true,
		SessionTTL:          24 * time.Hour,
		DefaultTimezone:     "Europe/Madrid",
		RegistrationEnabled: opts.registration,
		RemindersEnabled:    opts.reminders,
		BackupsEnabled:      opts.backups,
		DiagnosisEnabled:    opts.diagnosis,
		DiagnosisTimeout:    time.Minute,
		ClientIPHeader:      opts.clientIPHeader,
		Log:                 slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	return e
}

func (e *env) logIn(req *http.Request) {
	req.AddCookie(&http.Cookie{Name: "session", Value: e.token.Value()})
}

func (e *env) get(t *testing.T, path string, loggedIn bool) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
	if loggedIn {
		e.logIn(req)
	}
	return serve(e.handler, req)
}

func (e *env) post(t *testing.T, path string, form url.Values, loggedIn bool) response {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if loggedIn {
		e.logIn(req)
	}
	return serve(e.handler, req)
}

func (e *env) commandsOf(name string) []cqs.Command {
	var cmds []cqs.Command
	for _, call := range e.commands.HandleCalls() {
		if call.Cmd.Name() == name {
			cmds = append(cmds, call.Cmd)
		}
	}
	return cmds
}

type response struct {
	StatusCode int
	Header     http.Header
	Cookies    []*http.Cookie
	Body       string
}

func (r response) sessionCookie() *http.Cookie {
	for _, c := range r.Cookies {
		if c.Name == "session" {
			return c
		}
	}
	return nil
}

func serve(handler http.Handler, req *http.Request) response {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	resp := rec.Result()
	defer func() {
		_ = resp.Body.Close()
	}()
	body, _ := io.ReadAll(resp.Body)
	return response{StatusCode: resp.StatusCode, Header: resp.Header, Cookies: resp.Cookies(), Body: string(body)}
}

func newRequest(t *testing.T, method, path string, form url.Values) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(form.Encode()))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req
}

func (e *env) queriesOf(name string) []cqs.Query {
	var queries []cqs.Query
	for _, call := range e.queries.HandleCalls() {
		if call.Query.Name() == name {
			queries = append(queries, call.Query)
		}
	}
	return queries
}

func findView[T any](views []T, id uuid.UUID, idOf func(T) uuid.UUID, notFound error) (any, error) {
	for i := range views {
		if idOf(views[i]) == id {
			return views[i], nil
		}
	}
	return nil, notFound
}

func byCase[T any](views []T, caseID uuid.UUID, caseOf func(T) uuid.UUID) []T {
	if caseID == uuid.Nil {
		return views
	}
	out := make([]T, 0, len(views))
	for _, v := range views {
		if caseOf(v) == caseID {
			out = append(out, v)
		}
	}
	return out
}

func (o *envOptions) answerCare(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.FindApplicationQuery:
		return findView(o.applications, q.ID, func(v app.ApplicationView) uuid.UUID { return v.ID }, care.ErrNotFound)
	case app.ListSchedulesQuery:
		return byCase(o.schedules, q.CaseID, func(v app.ScheduleView) uuid.UUID { return v.CaseID }), nil
	case app.ListApplicationsQuery:
		return byCase(o.applications, q.CaseID, func(v app.ApplicationView) uuid.UUID { return v.CaseID }), nil
	case app.DashboardQuery:
		return o.dashboard, nil
	case app.FindScheduleQuery:
		return findView(o.schedules, q.ID, func(v app.ScheduleView) uuid.UUID { return v.ID }, care.ErrScheduleNotFound)
	case app.AgendaCalendarQuery:
		return o.calendar, nil
	}
	return o.applications, nil
}

func (o *envOptions) answerHealth(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.ListCasesQuery:
		views := make([]app.CaseView, 0, len(o.cases))
		for i := range o.cases {
			if q.TreeID == uuid.Nil || o.cases[i].Includes(q.TreeID) {
				views = append(views, o.cases[i])
			}
		}
		return views, nil
	case app.FindCaseQuery:
		return findView(o.cases, q.ID, func(v app.CaseView) uuid.UUID { return v.ID }, health.ErrCaseNotFound)
	case app.FindProblemQuery:
		return findView(o.problems, q.ID, func(v app.ProblemView) uuid.UUID { return v.ID }, health.ErrProblemNotFound)
	case app.ProblemKnowledgeQuery:
		return o.knowledge, nil
	case app.CaseAdviceQuery:
		return o.advice, nil
	}
	return o.problems, nil
}

func byTree(views []app.WorkView, treeID uuid.UUID) []app.WorkView {
	if treeID == uuid.Nil {
		return views
	}
	out := []app.WorkView{}
	for i := range views {
		if views[i].Includes(treeID) {
			out = append(out, views[i])
		}
	}
	return out
}

func worksOfCase(views []app.WorkView, caseID uuid.UUID) []app.WorkView {
	if caseID == uuid.Nil {
		return views
	}
	out := []app.WorkView{}
	for i := range views {
		if views[i].CaseID == caseID {
			out = append(out, views[i])
		}
	}
	return out
}

func (o *envOptions) answerWorks(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.ListWorksQuery:
		out := []app.WorkView{}
		views := worksOfCase(byTree(o.works, q.TreeID), q.CaseID)
		for i := range views {
			if q.Kind == "" || views[i].Kind == q.Kind {
				out = append(out, views[i])
			}
		}
		return out, nil
	case app.FindWorkQuery:
		return findView(o.works, q.ID, func(v app.WorkView) uuid.UUID { return v.ID }, work.ErrNotFound)
	case app.FindPlannedWorkQuery:
		return findView(o.planned, q.ID, func(v app.WorkView) uuid.UUID { return v.ID }, work.ErrPlannedNotFound)
	}
	q, _ := query.(app.ListPlannedWorksQuery)
	return worksOfCase(byTree(o.planned, q.TreeID), q.CaseID), nil
}

func (o *envOptions) answer(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.ListSpeciesQuery:
		return o.species, nil
	case app.FindSpeciesQuery:
		return findView(o.species, q.ID, func(v app.SpeciesView) uuid.UUID { return v.ID }, species.ErrNotFound)
	case app.ListProductsQuery:
		return o.products, nil
	case app.FindProductQuery:
		return findView(o.products, q.ID, func(v app.ProductView) uuid.UUID { return v.ID }, product.ErrNotFound)
	case app.ListTreesQuery:
		if q.Deleted {
			return o.deletedTrees, nil
		}
		return o.trees, nil
	case app.FindTreeQuery:
		return findView(o.trees, q.ID, func(v app.TreeView) uuid.UUID { return v.ID }, tree.ErrNotFound)
	case app.ListTreePhotosQuery:
		if _, err := findView(o.trees, q.TreeID, func(v app.TreeView) uuid.UUID { return v.ID }, tree.ErrNotFound); err != nil {
			return nil, err
		}
		return o.photos, nil
	case app.ListApplicationsQuery, app.FindApplicationQuery, app.ListSchedulesQuery, app.FindScheduleQuery, app.DashboardQuery, app.AgendaCalendarQuery:
		return o.answerCare(query)
	case app.ListCasesQuery, app.FindCaseQuery, app.ListProblemsQuery, app.FindProblemQuery, app.ProblemKnowledgeQuery, app.CaseAdviceQuery:
		return o.answerHealth(query)
	case app.ListWorksQuery, app.FindWorkQuery, app.ListPlannedWorksQuery, app.FindPlannedWorkQuery:
		return o.answerWorks(query)
	case app.ListAlertsQuery, app.CountAlertsQuery, app.ReadPhotoQuery, app.ListWorkTemplatesQuery, app.FindWorkTemplateQuery,
		app.ListRulesQuery, app.FindRuleQuery, app.ApplicationAdviceQuery, app.ReplacedSchedulesQuery, app.ExportQuery, app.FindBackupQuery,
		app.ListCopiesQuery, app.FindCopyQuery:
		return o.answerOther(query)
	case app.ListMemosQuery, app.FindMemoQuery, app.ListDoneMemosQuery, app.ListFeedingPlansQuery, app.FindFeedingPlanQuery:
		return o.answerMemos(query)
	}
	return nil, cqs.NewInvalidQueryError("known", query.Name())
}

func (o *envOptions) answerMemos(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.ListFeedingPlansQuery:
		return o.plans, nil
	case app.FindFeedingPlanQuery:
		if q.Year != 0 && q.Year < 2000 {
			return nil, care.ErrInvalidWeek
		}
		return findView(o.plans, q.ID, func(v app.FeedingPlanView) uuid.UUID { return v.ID }, care.ErrPlanNotFound)
	case app.FindMemoQuery:
		return findView(o.memos, q.ID, func(v app.MemoView) uuid.UUID { return v.ID }, memo.ErrNotFound)
	case app.ListDoneMemosQuery:
		done := byCase(o.doneMemos, q.CaseID, func(v app.DoneMemoView) uuid.UUID { return v.CaseID })
		view := app.DoneMemosView{Items: done}
		if q.Limit > 0 && len(done) > q.Limit {
			view.Items, view.More = done[:q.Limit], true
		}
		return view, nil
	}
	q, _ := query.(app.ListMemosQuery)
	out := []app.MemoView{}
	found := byCase(o.memos, q.CaseID, func(v app.MemoView) uuid.UUID { return v.CaseID })
	for i := range found {
		if q.TreeID == uuid.Nil || slices.ContainsFunc(found[i].Trees, func(t app.NamedRef) bool { return t.ID == q.TreeID }) {
			out = append(out, found[i])
		}
	}
	return out, nil
}

func (o *envOptions) answerOther(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.ListRulesQuery, app.FindRuleQuery, app.ApplicationAdviceQuery, app.ReplacedSchedulesQuery:
		return o.answerRules(query)
	case app.ListAlertsQuery:
		return o.alerts, nil
	case app.CountAlertsQuery:
		return o.alertCount, nil
	case app.ListWorkTemplatesQuery:
		return slices.Clone(o.templates), nil
	case app.FindWorkTemplateQuery:
		return findView(o.templates, q.ID, func(v app.WorkTemplateView) uuid.UUID { return v.ID }, work.ErrTemplateNotFound)
	case app.ListCopiesQuery:
		return o.copies, nil
	case app.FindCopyQuery:
		return o.copy, nil
	case app.FindBackupQuery:
		return o.backup, nil
	case app.ExportQuery:
		return o.export, o.exportErr
	case app.ReadPhotoQuery:
		if err := o.photoErrs[q.ID]; err != nil {
			return nil, err
		}
		contentType, ok := o.files[q.ID]
		if !ok || q.Size == "huge" {
			return nil, photo.ErrNotFound
		}
		return app.PhotoFile{Body: io.NopCloser(strings.NewReader(q.Size + " bytes")), ContentType: contentType}, nil
	}
	return nil, cqs.NewInvalidQueryError("known", query.Name())
}

func (o *envOptions) answerRules(query cqs.Query) (any, error) {
	switch q := query.(type) {
	case app.FindRuleQuery:
		return findView(o.rules, q.ID, func(v app.RuleView) uuid.UUID { return v.ID }, rule.ErrNotFound)
	case app.ListRulesQuery:
		out := []app.RuleView{}
		for i := range o.rules {
			v := &o.rules[i]
			follows := q.WorkKind == "" || rule.Trigger(v.Trigger).FollowsWork(work.Kind(q.WorkKind))
			inTrees := len(q.TreeIDs) == 0 || slices.ContainsFunc(v.Trees, func(t app.NamedRef) bool { return slices.Contains(q.TreeIDs, t.ID) })
			inMonth := q.Month == 0 || slices.Contains(v.Months, int(q.Month))
			if follows && inTrees && inMonth && (q.Problem == uuid.Nil || v.Problem.ID == q.Problem) {
				out = append(out, *v)
			}
		}
		return out, nil
	case app.ReplacedSchedulesQuery:
		return slices.Clone(o.replaced), nil
	}
	return o.ruleAdvice, nil
}
