package web_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/stretchr/testify/require"
)

func newHandler(t *testing.T, readiness web.ReadinessChecker) http.Handler {
	t.Helper()
	bundle, err := i18n.NewBundle("ca")
	require.NoError(t, err)
	if readiness == nil {
		readiness = &ReadinessCheckerMock{PingFunc: func(context.Context) error { return nil }}
	}
	handler, err := web.NewHandler(&web.Options{Bundle: bundle, Readiness: readiness, CookieSecure: true, Log: slog.New(slog.DiscardHandler)})
	require.NoError(t, err)
	return handler
}

type response struct {
	StatusCode int
	Header     http.Header
	Cookies    []*http.Cookie
	Body       string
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

func TestHandler_Health(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, path     string
		pingErr        error
		expectedStatus int
		expectedBody   string
	}{
		{name: "the liveness endpoint", path: "/healthz", pingErr: errors.New("down"), expectedStatus: http.StatusOK, expectedBody: "ok"},
		{name: "the readiness endpoint and a reachable database", path: "/readyz", expectedStatus: http.StatusOK, expectedBody: "ok"},
		{
			name: "the readiness endpoint and an unreachable database", path: "/readyz", pingErr: errors.New("down"),
			expectedStatus: http.StatusServiceUnavailable, expectedBody: "database unavailable",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it answers with the expected status`, func(t *testing.T) {
			t.Parallel()
			readiness := &ReadinessCheckerMock{PingFunc: func(context.Context) error { return tt.pingErr }}

			resp := serve(newHandler(t, readiness), httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, http.NoBody))

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedBody, resp.Body)
		})
	}
}

func TestHandler_Pages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, path, cookie, acceptLanguage string
		expectedStatus                     int
		expectedLocale, expectedText       string
	}{
		{name: "the home page without preferences", path: "/", expectedStatus: http.StatusOK, expectedLocale: "ca", expectedText: "Benvingut a bonsaiKeeper"},
		{
			name: "the home page from an English browser", path: "/", acceptLanguage: "en-US,en;q=0.9",
			expectedStatus: http.StatusOK, expectedLocale: "en", expectedText: "Welcome to bonsaiKeeper",
		},
		{
			name: "the home page with a Catalan cookie from an English browser", path: "/", cookie: "ca", acceptLanguage: "en",
			expectedStatus: http.StatusOK, expectedLocale: "ca", expectedText: "Benvingut a bonsaiKeeper",
		},
		{name: "an unknown page", path: "/missing", cookie: "en", expectedStatus: http.StatusNotFound, expectedLocale: "en", expectedText: "Page not found"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it renders the page in the expected language with the security headers`, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, http.NoBody)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "locale", Value: tt.cookie})
			}
			if tt.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tt.acceptLanguage)
			}

			resp := serve(newHandler(t, nil), req)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, "text/html; charset=utf-8", resp.Header.Get("Content-Type"))
			require.Equal(t, tt.expectedLocale, resp.Header.Get("Content-Language"))
			require.Contains(t, resp.Body, `<html lang="`+tt.expectedLocale+`">`)
			require.Contains(t, resp.Body, tt.expectedText)
			require.Contains(t, resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'")
			require.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
		})
	}
}

func TestHandler_Static(t *testing.T) {
	t.Parallel()
	t.Run(`Given the home page,
	when its versioned stylesheet is requested,
	then it is served with an immutable cache`, func(t *testing.T) {
		t.Parallel()
		handler := newHandler(t, nil)
		page := serve(handler, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
		href := regexp.MustCompile(`/static/css/app\.css\?v=[0-9a-f]+`).FindString(page.Body)
		require.NotEmpty(t, href)

		resp := serve(handler, httptest.NewRequestWithContext(t.Context(), http.MethodGet, href, http.NoBody))

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "public, max-age=31536000, immutable", resp.Header.Get("Cache-Control"))
		require.Contains(t, resp.Body, ".bk-shell")
	})

	t.Run(`Given a static file without version,
	when it is requested,
	then it must be revalidated`, func(t *testing.T) {
		t.Parallel()

		resp := serve(newHandler(t, nil), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/logo.svg", http.NoBody))

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "no-cache", resp.Header.Get("Cache-Control"))
	})
}

func TestHandler_ChangeLocale(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, locale, redirect, origin string
		expectedStatus                 int
		expectedLocation               string
	}{
		{name: "a supported locale and a local page", locale: "en", redirect: "/missing?x=1", expectedStatus: http.StatusSeeOther, expectedLocation: "/missing?x=1"},
		{name: "a supported locale and an external page", locale: "en", redirect: "//evil.example", expectedStatus: http.StatusSeeOther, expectedLocation: "/"},
		{name: "a supported locale and a backslash page", locale: "ca", redirect: "/\\evil.example", expectedStatus: http.StatusSeeOther, expectedLocation: "/"},
		{name: "an unsupported locale", locale: "fr", redirect: "/", expectedStatus: http.StatusBadRequest},
		{name: "a request from another site", locale: "en", redirect: "/", origin: "https://evil.example", expectedStatus: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the locale is changed,
		then it answers with the expected status`, func(t *testing.T) {
			t.Parallel()
			form := url.Values{"locale": {tt.locale}, "redirect": {tt.redirect}}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/locale", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}

			resp := serve(newHandler(t, nil), req)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			if tt.expectedStatus != http.StatusSeeOther {
				require.Empty(t, resp.Cookies)
				return
			}
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			cookies := resp.Cookies
			require.Len(t, cookies, 1)
			require.Equal(t, "locale", cookies[0].Name)
			require.Equal(t, tt.locale, cookies[0].Value)
			require.True(t, cookies[0].HttpOnly)
			require.True(t, cookies[0].Secure)
			require.Equal(t, http.SameSiteLaxMode, cookies[0].SameSite)
		})
	}
}
