package web_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandler_ConfirmDialog(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		locale           string
		loggedIn         bool
		expectedContains []string
		expectedMissing  []string
	}{
		{
			name: "a page in Catalan", locale: "ca", loggedIn: true,
			expectedContains: []string{
				`<dialog class="bk-dialog bk-confirm" id="confirm-dialog" aria-labelledby="confirm-dialog-title">`, `<form method="dialog">`,
				`<button type="submit" value="cancel" class="btn btn-outline-secondary" autofocus>Cancel·la</button>`,
				`<button type="submit" value="ok" class="btn btn-danger"><i class="bi bi-trash" aria-hidden="true"></i> Esborra</button>`,
			},
		},
		{
			name: "a page in English", locale: "en", loggedIn: true,
			expectedContains: []string{`autofocus>Cancel</button>`, `</i> Delete</button>`},
		},
		{name: "the login page", locale: "ca", expectedMissing: []string{`id="confirm-dialog"`}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it has the confirmation dialog only where something can be deleted`, func(t *testing.T) {
			t.Parallel()
			path := "/"
			if !tt.loggedIn {
				path = "/login"
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
			require.NoError(t, err)
			req.Header.Set("Accept-Language", tt.locale)
			e := newEnv(t, nil)
			if tt.loggedIn {
				e.logIn(req)
			}

			resp := serve(e.handler, req)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, want := range tt.expectedContains {
				require.Contains(t, resp.Body, want)
			}
			for _, missing := range tt.expectedMissing {
				require.NotContains(t, resp.Body, missing)
			}
		})
	}
}
