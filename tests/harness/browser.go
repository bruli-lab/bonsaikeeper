//go:build functional

package harness

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type Browser struct {
	client *http.Client
}

type Page struct {
	Status int
	Path   string
	Header http.Header
	Body   string
}

type File struct {
	Field string
	Name  string
	Data  []byte
}

func NewBrowser(t *testing.T) *Browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &Browser{client: &http.Client{Jar: jar}}
}

func (b *Browser) Get(t *testing.T, target string) Page {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	require.NoError(t, err)
	return b.do(t, req)
}

func (b *Browser) Post(t *testing.T, target string, form url.Values) Page {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.do(t, req)
}

func (b *Browser) PostFiles(t *testing.T, target string, files []File, header http.Header) Page {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, f := range files {
		part, err := writer.CreateFormFile(f.Field, f.Name)
		require.NoError(t, err)
		_, err = part.Write(f.Data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, &body)
	require.NoError(t, err)
	for key, values := range header {
		req.Header[key] = values
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return b.do(t, req)
}

func (b *Browser) do(t *testing.T, req *http.Request) Page {
	t.Helper()
	resp, err := b.client.Do(req)
	require.NoError(t, err)
	defer func() {
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return Page{Status: resp.StatusCode, Path: resp.Request.URL.RequestURI(), Header: resp.Header, Body: string(body)}
}
