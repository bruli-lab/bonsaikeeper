package web_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type envOptions struct {
	readiness     web.ReadinessChecker
	setupRequired bool
	registration  bool
	commandErrs   map[string]error
	queryErr      error
	admin         bool
	species       []app.SpeciesView
	products      []app.ProductView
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
		user:  app.UserView{ID: uuid.New(), Email: "pau@example.com", Name: "Pau", Timezone: "Europe/Madrid", IsAdmin: opts.admin},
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
		case app.ListSpeciesQuery:
			return opts.species, nil
		case app.FindSpeciesQuery:
			for i := range opts.species {
				if opts.species[i].ID == q.ID {
					return opts.species[i], nil
				}
			}
			return nil, species.ErrNotFound
		case app.ListProductsQuery:
			return opts.products, nil
		case app.FindProductQuery:
			for i := range opts.products {
				if opts.products[i].ID == q.ID {
					return opts.products[i], nil
				}
			}
			return nil, product.ErrNotFound
		}
		return nil, cqs.NewInvalidQueryError("known", query.Name())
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
