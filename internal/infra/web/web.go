package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

//go:generate go tool moq -out readiness_checker_mock_test.go -pkg web_test . ReadinessChecker

const (
	localeCookie     = "locale"
	localeCookieAge  = 365 * 24 * time.Hour
	readinessTimeout = 2 * time.Second
	pageHome         = "home"
)

//go:embed views/*.html
var viewsFS embed.FS

//go:embed static
var staticFS embed.FS

type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

type Options struct {
	Bundle              *i18n.Bundle
	Readiness           ReadinessChecker
	Commands            cqs.CommandHandler
	Queries             cqs.QueryHandler
	CookieSecure        bool
	SessionTTL          time.Duration
	DefaultTimezone     string
	RegistrationEnabled bool
	RemindersEnabled    bool
	BackupsEnabled      bool
	DiagnosisEnabled    bool
	DiagnosisTimeout    time.Duration
	ClientIPHeader      string
	Log                 *slog.Logger
}

type server struct {
	opts         Options
	pages        map[string]*template.Template
	assets       map[string]string
	loginLimits  *attemptLimiter
	clientLimits *attemptLimiter
	uploadSlots  chan struct{}
}

func NewHandler(opts *Options) (http.Handler, error) {
	assets, err := assetVersions()
	if err != nil {
		return nil, err
	}
	a := &server{
		opts:         *opts,
		assets:       assets,
		loginLimits:  newAttemptLimiter(loginAttemptEvery, loginAttemptBurst),
		clientLimits: newAttemptLimiter(clientAttemptEvery, clientAttemptBurst),
		uploadSlots:  make(chan struct{}, maxUploadsAtOnce),
	}
	if a.pages, err = parsePages(template.FuncMap{"asset": a.asset, "list": list}); err != nil {
		return nil, err
	}
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, fmt.Errorf("failed to open static files: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /readyz", a.readyz)
	mux.Handle("GET /static/", cacheStatic(http.StripPrefix("/static/", http.FileServerFS(static))))
	mux.HandleFunc("POST /locale", a.changeLocale)
	mux.HandleFunc("GET /setup", a.setupForm)
	mux.HandleFunc("POST /setup", a.setup)
	mux.HandleFunc("GET /register", a.registerForm)
	mux.HandleFunc("POST /register", a.register)
	mux.HandleFunc("GET /login", a.loginForm)
	mux.HandleFunc("POST /login", a.login)
	mux.Handle("POST /logout", a.requireUser(http.HandlerFunc(a.logout)))
	mux.Handle("GET /profile", a.requireUser(http.HandlerFunc(a.profile)))
	mux.Handle("POST /profile", a.requireUser(http.HandlerFunc(a.updateProfile)))
	mux.Handle("POST /profile/password", a.requireUser(http.HandlerFunc(a.changePassword)))
	mux.Handle("POST /profile/reminders", a.requireUser(http.HandlerFunc(a.updateReminders)))
	mux.Handle("POST /profile/dosing", a.requireUser(http.HandlerFunc(a.updateDosing)))
	mux.Handle("POST /profile/alerts", a.requireUser(http.HandlerFunc(a.updateAlertThresholds)))
	if a.opts.BackupsEnabled {
		mux.Handle("POST /profile/backup", a.requireUser(http.HandlerFunc(a.saveBackup)))
		mux.Handle("POST /profile/backup/test", a.requireUser(http.HandlerFunc(a.testBackup)))
		mux.Handle("POST /profile/backup/run", a.requireUser(http.HandlerFunc(a.requestBackup)))
		mux.Handle("GET /profile/recovery", a.requireUser(http.HandlerFunc(a.recoveryCopies)))
		mux.Handle("POST /profile/recovery", a.requireUser(http.HandlerFunc(a.requestRecovery)))
		mux.Handle("GET /profile/recovery/{copy}", a.requireUser(http.HandlerFunc(a.recoveryCopy)))
		mux.Handle("POST /profile/backup/delete", a.requireUser(http.HandlerFunc(a.deleteBackup)))
	}
	mux.Handle("GET /profile/export", a.requireUser(http.HandlerFunc(a.exportData)))
	mux.Handle("GET /species", a.requireUser(http.HandlerFunc(a.speciesPage)))
	mux.Handle("GET /admin/species", a.requireAdmin(http.HandlerFunc(a.adminSpecies)))
	mux.Handle("GET /admin/species/new", a.requireAdmin(http.HandlerFunc(a.newSpeciesForm)))
	mux.Handle("POST /admin/species", a.requireAdmin(http.HandlerFunc(a.createSpecies)))
	mux.Handle("GET /admin/species/{id}", a.requireAdmin(http.HandlerFunc(a.editSpeciesForm)))
	mux.Handle("POST /admin/species/{id}", a.requireAdmin(http.HandlerFunc(a.updateSpecies)))
	mux.Handle("POST /admin/species/{id}/delete", a.requireAdmin(http.HandlerFunc(a.deleteSpecies)))
	mux.Handle("GET /trees", a.requireUser(http.HandlerFunc(a.treesPage)))
	mux.Handle("GET /trees/new", a.requireUser(http.HandlerFunc(a.newTreeForm)))
	mux.Handle("GET /trees/deleted", a.requireUser(http.HandlerFunc(a.deletedTreesPage)))
	mux.Handle("POST /trees/{id}/recover", a.requireUser(http.HandlerFunc(a.recoverTree)))
	mux.Handle("POST /trees/{id}/purge", a.requireUser(http.HandlerFunc(a.purgeTree)))
	mux.Handle("POST /trees/new", a.requireUser(http.HandlerFunc(a.createTree)))
	mux.Handle("GET /trees/{id}", a.requireUser(http.HandlerFunc(a.treePage)))
	mux.Handle("GET /trees/{id}/edit", a.requireUser(http.HandlerFunc(a.editTreeForm)))
	mux.Handle("POST /trees/{id}/edit", a.requireUser(http.HandlerFunc(a.updateTree)))
	mux.Handle("POST /trees/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteTree)))
	mux.Handle("POST /trees/{id}/photos", a.requireUser(http.HandlerFunc(a.uploadTreePhotos)))
	mux.Handle("GET /trees/{id}/photos/{photo}", a.requireUser(http.HandlerFunc(a.photoPage)))
	mux.Handle("POST /trees/{id}/photos/{photo}", a.requireUser(http.HandlerFunc(a.describePhoto)))
	mux.Handle("POST /trees/{id}/photos/{photo}/cover", a.requireUser(http.HandlerFunc(a.setTreeCover)))
	mux.Handle("POST /trees/{id}/photos/{photo}/delete", a.requireUser(http.HandlerFunc(a.deletePhoto)))
	mux.Handle("GET /trees/{id}/compare", a.requireUser(http.HandlerFunc(a.comparePage)))
	mux.Handle("GET /photos/{id}/{size}", a.requireUser(http.HandlerFunc(a.servePhoto)))
	mux.Handle("GET /products", a.requireUser(http.HandlerFunc(a.productsPage)))
	mux.Handle("POST /products", a.requireUser(http.HandlerFunc(a.selectProducts)))
	mux.Handle("GET /products/new", a.requireUser(http.HandlerFunc(a.newProductForm)))
	mux.Handle("POST /products/new", a.requireUser(http.HandlerFunc(a.createProduct)))
	mux.Handle("GET /products/{id}", a.requireUser(http.HandlerFunc(a.productPage)))
	mux.Handle("GET /products/{id}/edit", a.requireUser(http.HandlerFunc(a.editProductForm)))
	mux.Handle("POST /products/{id}/edit", a.requireUser(http.HandlerFunc(a.updateProduct)))
	mux.Handle("POST /products/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteProduct)))
	mux.Handle("POST /products/{id}/label", a.requireUser(http.HandlerFunc(a.uploadLabel)))
	mux.Handle("POST /products/{id}/label/delete", a.requireUser(http.HandlerFunc(a.deleteLabel)))
	mux.Handle("GET /applications", a.requireUser(http.HandlerFunc(a.applicationsPage)))
	mux.Handle("GET /applications/new", a.requireUser(http.HandlerFunc(a.newApplicationForm)))
	mux.Handle("POST /applications/new", a.requireUser(http.HandlerFunc(a.logApplication)))
	mux.Handle("GET /applications/{id}", a.requireUser(http.HandlerFunc(a.applicationPage)))
	mux.Handle("POST /applications/{id}", a.requireUser(http.HandlerFunc(a.updateApplication)))
	mux.Handle("POST /applications/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteApplication)))
	mux.Handle("GET /schedules", a.requireUser(http.HandlerFunc(a.schedulesPage)))
	mux.Handle("GET /schedules/new", a.requireUser(http.HandlerFunc(a.newScheduleForm)))
	mux.Handle("GET /schedules/calendar", a.requireUser(http.HandlerFunc(a.calendarPage)))
	mux.Handle("POST /schedules/new", a.requireUser(http.HandlerFunc(a.createSchedule)))
	mux.Handle("GET /schedules/{id}", a.requireUser(http.HandlerFunc(a.schedulePage)))
	mux.Handle("POST /schedules/{id}", a.requireUser(http.HandlerFunc(a.updateSchedule)))
	mux.Handle("POST /schedules/{id}/done", a.requireUser(http.HandlerFunc(a.doSchedule)))
	mux.Handle("POST /schedules/{id}/postpone", a.requireUser(http.HandlerFunc(a.postponeSchedule)))
	mux.Handle("POST /schedules/{id}/skip", a.requireUser(http.HandlerFunc(a.skipSchedule)))
	mux.Handle("POST /schedules/{id}/pause", a.requireUser(http.HandlerFunc(a.pauseSchedule)))
	mux.Handle("POST /schedules/{id}/resume", a.requireUser(http.HandlerFunc(a.resumeSchedule)))
	mux.Handle("POST /schedules/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteSchedule)))
	mux.Handle("GET /plans", a.requireUser(http.HandlerFunc(a.plansPage)))
	mux.Handle("GET /plans/new", a.requireUser(http.HandlerFunc(a.newPlanForm)))
	mux.Handle("POST /plans/new", a.requireUser(http.HandlerFunc(a.createPlan)))
	mux.Handle("GET /plans/{id}", a.requireUser(http.HandlerFunc(a.planPage)))
	mux.Handle("POST /plans/{id}", a.requireUser(http.HandlerFunc(a.updatePlan)))
	mux.Handle("POST /plans/{id}/delete", a.requireUser(http.HandlerFunc(a.deletePlan)))
	mux.Handle("POST /plans/{id}/done", a.requireUser(http.HandlerFunc(a.doPlanWeek)))
	mux.Handle("POST /plans/{id}/postpone", a.requireUser(http.HandlerFunc(a.postponePlanWeek)))
	mux.Handle("POST /plans/{id}/pause", a.requireUser(http.HandlerFunc(a.pausePlan)))
	mux.Handle("POST /plans/{id}/weeks/{year}/{week}/skip", a.requireUser(http.HandlerFunc(a.skipPlanWeek)))
	mux.Handle("POST /plans/{id}/weeks/{year}/{week}/restore", a.requireUser(http.HandlerFunc(a.restorePlanWeek)))
	mux.Handle("GET /plans/{id}/bottles/new", a.requireUser(http.HandlerFunc(a.newBottleForm)))
	mux.Handle("POST /plans/{id}/bottles/new", a.requireUser(http.HandlerFunc(a.saveBottle)))
	mux.Handle("GET /plans/{id}/bottles/{bottle}", a.requireUser(http.HandlerFunc(a.bottlePage)))
	mux.Handle("POST /plans/{id}/bottles/{bottle}", a.requireUser(http.HandlerFunc(a.saveBottle)))
	mux.Handle("POST /plans/{id}/bottles/{bottle}/delete", a.requireUser(http.HandlerFunc(a.deletePlanBottle)))
	mux.Handle("GET /works", a.requireUser(http.HandlerFunc(a.worksPage)))
	mux.Handle("GET /works/new", a.requireUser(http.HandlerFunc(a.newWorkForm)))
	mux.Handle("POST /works/new", a.requireUser(http.HandlerFunc(a.logWork)))
	mux.Handle("GET /works/{id}", a.requireUser(http.HandlerFunc(a.workPage)))
	mux.Handle("POST /works/{id}", a.requireUser(http.HandlerFunc(a.updateWork)))
	mux.Handle("POST /works/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteWork)))
	mux.Handle("GET /planned-works/new", a.requireUser(http.HandlerFunc(a.newPlannedWorkForm)))
	mux.Handle("POST /planned-works/new", a.requireUser(http.HandlerFunc(a.planWork)))
	mux.Handle("POST /trees/{id}/usual-works", a.requireUser(http.HandlerFunc(a.planUsualWork)))
	mux.Handle("GET /trees/{id}/usual-works", a.requireUser(http.HandlerFunc(a.usualWorksPage)))
	mux.Handle("POST /trees/{id}/usual-works/answer", a.requireUser(http.HandlerFunc(a.answerUsualWorks)))
	mux.Handle("GET /planned-works/{id}", a.requireUser(http.HandlerFunc(a.plannedWorkPage)))
	mux.Handle("POST /planned-works/{id}", a.requireUser(http.HandlerFunc(a.updatePlannedWork)))
	mux.Handle("POST /planned-works/{id}/done", a.requireUser(http.HandlerFunc(a.doPlannedWork)))
	mux.Handle("POST /planned-works/{id}/postpone", a.requireUser(http.HandlerFunc(a.postponePlannedWork)))
	mux.Handle("POST /planned-works/{id}/delete", a.requireUser(http.HandlerFunc(a.deletePlannedWork)))
	mux.Handle("GET /reminders/new", a.requireUser(http.HandlerFunc(a.newMemoForm)))
	mux.Handle("POST /reminders/new", a.requireUser(http.HandlerFunc(a.createMemo)))
	mux.Handle("GET /reminders/{id}", a.requireUser(http.HandlerFunc(a.memoPage)))
	mux.Handle("POST /reminders/{id}", a.requireUser(http.HandlerFunc(a.updateMemo)))
	mux.Handle("POST /reminders/{id}/done", a.requireUser(http.HandlerFunc(a.doMemo)))
	mux.Handle("POST /reminders/{id}/postpone", a.requireUser(http.HandlerFunc(a.postponeMemo)))
	mux.Handle("POST /reminders/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteMemo)))
	mux.Handle("POST /reminders/done/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteDoneMemo)))
	mux.Handle("GET /rules", a.requireUser(http.HandlerFunc(a.rulesPage)))
	mux.Handle("GET /rules/new", a.requireUser(http.HandlerFunc(a.newRuleForm)))
	mux.Handle("POST /rules/new", a.requireUser(http.HandlerFunc(a.createRule)))
	mux.Handle("GET /rules/after", a.requireUser(http.HandlerFunc(a.rulesAfterPage)))
	mux.Handle("GET /rules/{id}", a.requireUser(http.HandlerFunc(a.rulePage)))
	mux.Handle("POST /rules/{id}", a.requireUser(http.HandlerFunc(a.updateRule)))
	mux.Handle("POST /rules/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteRule)))
	mux.Handle("GET /alerts", a.requireUser(http.HandlerFunc(a.alertsPage)))
	mux.Handle("POST /alerts/dismiss", a.requireUser(http.HandlerFunc(a.dismissAlert)))
	mux.Handle("POST /alerts/restore", a.requireUser(http.HandlerFunc(a.restoreAlert)))
	mux.Handle("GET /health", a.requireUser(http.HandlerFunc(a.healthPage)))
	mux.Handle("GET /health/new", a.requireUser(http.HandlerFunc(a.newCaseForm)))
	mux.Handle("POST /health/new", a.requireUser(http.HandlerFunc(a.openCase)))
	mux.Handle("GET /health/{id}", a.requireUser(http.HandlerFunc(a.casePage)))
	mux.Handle("GET /health/{id}/edit", a.requireUser(http.HandlerFunc(a.editCaseForm)))
	mux.Handle("POST /health/{id}/edit", a.requireUser(http.HandlerFunc(a.updateCase)))
	mux.Handle("POST /health/{id}/diagnose", a.requireUser(http.HandlerFunc(a.diagnoseCase)))
	mux.Handle("POST /health/{id}/suggest", a.requireUser(http.HandlerFunc(a.suggestDiagnosis)))
	mux.Handle("POST /health/{id}/suggestion/{problem}/dismiss", a.requireUser(http.HandlerFunc(a.dismissCandidate)))
	mux.Handle("POST /health/{id}/species-check", a.requireUser(http.HandlerFunc(a.planSpeciesCheck)))
	mux.Handle("POST /health/{id}/observations", a.requireUser(http.HandlerFunc(a.addObservation)))
	mux.Handle("POST /health/{id}/observations/{observation}/delete", a.requireUser(http.HandlerFunc(a.deleteObservation)))
	mux.Handle("POST /health/{id}/close", a.requireUser(http.HandlerFunc(a.closeCase)))
	mux.Handle("POST /health/{id}/reopen", a.requireUser(http.HandlerFunc(a.reopenCase)))
	mux.Handle("POST /health/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteCase)))
	mux.Handle("GET /problems", a.requireUser(http.HandlerFunc(a.problemsPage)))
	mux.Handle("GET /problems/new", a.requireUser(http.HandlerFunc(a.newProblemForm)))
	mux.Handle("POST /problems/new", a.requireUser(http.HandlerFunc(a.createProblem)))
	mux.Handle("GET /problems/{id}", a.requireUser(http.HandlerFunc(a.problemPage)))
	mux.Handle("GET /problems/{id}/edit", a.requireUser(http.HandlerFunc(a.editProblemForm)))
	mux.Handle("POST /problems/{id}/edit", a.requireUser(http.HandlerFunc(a.updateProblem)))
	mux.Handle("POST /problems/{id}/delete", a.requireUser(http.HandlerFunc(a.deleteProblem)))
	mux.Handle("GET /{$}", a.requireUser(http.HandlerFunc(a.home)))
	mux.Handle("/", a.optionalUser(http.HandlerFunc(a.notFound)))

	handler := securityHeaders(http.NewCrossOriginProtection().Handler(a.withLocalizer(mux)))
	return otelhttp.NewHandler(handler, "web", otelhttp.WithSpanNameFormatter(spanName)), nil
}

func spanName(_ string, r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.Method + " " + r.URL.Path
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (a *server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err := a.opts.Readiness.Ping(ctx); err != nil {
		span := trace.SpanFromContext(ctx)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		a.opts.Log.WarnContext(ctx, "Database is not ready", "err", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("database unavailable"))
		return
	}
	_, _ = w.Write([]byte("ok"))
}

func (a *server) notFound(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusNotFound, &view{Template: "not_found.html", TitleKey: "error.not_found.title"})
}

func (a *server) changeLocale(w http.ResponseWriter, r *http.Request) {
	locale := r.PostFormValue("locale")
	if !a.opts.Bundle.Supports(locale) {
		http.Error(w, "unsupported locale", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     localeCookie,
		Value:    locale,
		Path:     "/",
		MaxAge:   int(localeCookieAge.Seconds()),
		HttpOnly: true,
		Secure:   a.opts.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, localPath(r.PostFormValue("redirect")), http.StatusSeeOther)
}

func localPath(target string) string {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") || strings.ContainsAny(target, "\\\r\n") {
		return "/"
	}
	return target
}

type localizerKey struct{}

func (a *server) withLocalizer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		preferred := ""
		if cookie, err := r.Cookie(localeCookie); err == nil {
			preferred = cookie.Value
		}
		localizer := a.opts.Bundle.Localizer(preferred, r.Header.Get("Accept-Language"))
		w.Header().Set("Content-Language", localizer.Locale())
		w.Header().Add("Vary", "Accept-Language, Cookie")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), localizerKey{}, localizer)))
	})
}

func localizerFrom(ctx context.Context) i18n.Localizer {
	localizer, _ := ctx.Value(localizerKey{}).(i18n.Localizer)
	return localizer
}

func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; style-src 'self' https://cdn.jsdelivr.net; " +
		"font-src 'self' https://cdn.jsdelivr.net; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(self), geolocation=(), microphone=()")
		next.ServeHTTP(w, r)
	})
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("v") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

func assetVersions() (map[string]string, error) {
	versions := map[string]string{}
	err := fs.WalkDir(staticFS, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := staticFS.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		versions[strings.TrimPrefix(path, "static/")] = hex.EncodeToString(sum[:6])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to hash static files: %w", err)
	}
	return versions, nil
}

func (a *server) asset(path string) (string, error) {
	version, ok := a.assets[path]
	if !ok {
		return "", fmt.Errorf("unknown asset %q", path)
	}
	return "/static/" + path + "?v=" + version, nil
}

func list(values ...any) []any {
	return values
}

func parsePages(funcs template.FuncMap) (map[string]*template.Template, error) {
	files, err := fs.Glob(viewsFS, "views/*.html")
	if err != nil {
		return nil, fmt.Errorf("failed to list views: %w", err)
	}
	pages := make(map[string]*template.Template, len(files))
	for _, file := range files {
		name := strings.TrimPrefix(file, "views/")
		if name == "layout.html" {
			continue
		}
		tpl, err := template.New(name).Funcs(funcs).ParseFS(viewsFS, "views/layout.html", file)
		if err != nil {
			return nil, fmt.Errorf("failed to parse view %s: %w", name, err)
		}
		pages[name] = tpl
	}
	return pages, nil
}

type view struct {
	Template string
	Root     string
	Page     string
	TitleKey string
	Data     any
}

type localeOption struct {
	Code   string
	Active bool
}

type pageData struct {
	i18n.Localizer
	User    *app.UserView
	Page    string
	Title   string
	Path    string
	Locales []localeOption
	Alerts  int
	Data    any
}

func (p *pageData) FormatDate(value string) string { return formatDate(p.Locale(), value) }

func (a *server) render(w http.ResponseWriter, r *http.Request, status int, v *view) {
	ctx := r.Context()
	localizer := localizerFrom(ctx)
	tpl, ok := a.pages[v.Template]
	if !ok {
		a.opts.Log.ErrorContext(ctx, "Unknown view", "template", v.Template)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	data := pageData{
		Localizer: localizer,
		Page:      v.Page,
		Title:     localizer.T(v.TitleKey),
		Path:      r.URL.RequestURI(),
		Data:      v.Data,
	}
	if u, ok := currentUser(ctx); ok {
		data.User = &u
	}
	for _, code := range a.opts.Bundle.Locales() {
		data.Locales = append(data.Locales, localeOption{Code: code, Active: code == localizer.Locale()})
	}
	root := v.Root
	if root == "" {
		root = "layout"
	}
	if data.User != nil && root == "layout" {
		data.Alerts = a.alertCount(r)
	}
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, root, &data); err != nil {
		a.opts.Log.ErrorContext(ctx, "Error rendering view", "template", v.Template, "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}
