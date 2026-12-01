//go:build infra

package ntfy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/ntfy"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const (
	ntfyImage    = "binwiederhier/ntfy:v2.38.3"
	actionsTopic = "actions-run"
)

type ntfyAction struct {
	Action  string            `json:"action"`
	Label   string            `json:"label"`
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Clear   bool              `json:"clear"`
}

type ntfyMessage struct {
	Event       string       `json:"event"`
	Click       string       `json:"click"`
	Title       string       `json:"title"`
	Message     string       `json:"message"`
	ContentType string       `json:"content_type"`
	Actions     []ntfyAction `json:"actions"`
}

func tracer() trace.Tracer {
	return noop.NewTracerProvider().Tracer("test")
}

func startNtfy(t *testing.T) string {
	t.Helper()
	container, err := testcontainers.Run(
		t.Context(),
		ntfyImage,
		testcontainers.WithCmd("serve"),
		testcontainers.WithExposedPorts("80/tcp"),
		testcontainers.WithEnv(map[string]string{"NTFY_AUTH_DEFAULT_ACCESS": "read-write"}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/v1/health").WithPort("80/tcp")),
	)
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	endpoint, err := container.PortEndpoint(t.Context(), "80/tcp", "http")
	require.NoError(t, err)
	return endpoint
}

func pollMessages(ctx context.Context, t *testing.T, serverURL, topic string) []ntfyMessage {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, serverURL+"/"+topic+"/json?poll=1", http.NoBody)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() {
		_ = resp.Body.Close()
	}()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var messages []ntfyMessage
	decoder := json.NewDecoder(resp.Body)
	for decoder.More() {
		var msg ntfyMessage
		require.NoError(t, decoder.Decode(&msg))
		messages = append(messages, msg)
	}
	return messages
}

func pressButton(ctx context.Context, t *testing.T, action *ntfyAction) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, action.Method, action.URL, bytes.NewBufferString(action.Body))
	require.NoError(t, err)
	for key, value := range action.Headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func publishAction(ctx context.Context, t *testing.T, serverURL, body string) {
	t.Helper()
	pressButton(ctx, t, &ntfyAction{Method: http.MethodPost, URL: serverURL + "/" + actionsTopic, Body: body})
}

func options(serverURL string) *ntfy.Options {
	return &ntfy.Options{URL: serverURL, User: "user", Password: "pass", ActionsTopic: actionsTopic}
}
