package claude_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/claude"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

var (
	mildewID = uuid.MustParse("4c9d0e1f-2a3b-4c4d-9e5f-6a7b8c9d0e1f")
	thripsID = uuid.MustParse("a0a0a0a0-0000-4000-8000-000000000001")
)

func request() *app.DiagnosisRequest {
	return &app.DiagnosisRequest{
		Locale: "ca", Month: time.December, DaysSince: 3, Parts: []string{"leaves"}, Symptoms: "Pols blanca a les fulles noves.",
		Trees: []app.DiagnosisTree{{ScientificName: "Quercus suber", SpeciesName: "Alzina surera"}},
		Problems: []app.DiagnosisProblem{
			{ID: mildewID, Name: "Oïdi", Kind: "fungus", Signs: "Pols blanca\na les fulles."},
			{ID: thripsID, Name: "Trips", Kind: "pest", Signs: "Ratlles platejades."},
		},
		Photos: []app.DiagnosisPhoto{{TakenOn: "2026-12-01", JPEG: []byte("jpeg-1")}, {TakenOn: "2026-11-30", JPEG: []byte("jpeg-2")}},
	}
}

func message(stopReason, text string) map[string]any {
	return map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-opus-5-5", "stop_reason": stopReason,
		"content": []map[string]any{{"type": "text", "text": text}},
		"usage": map[string]any{
			"input_tokens": 120, "output_tokens": 300, "cache_read_input_tokens": 2900, "cache_creation_input_tokens": 0,
		},
	}
}

type fakeAPI struct {
	mu     sync.Mutex
	bodies []map[string]any
	header []http.Header
}

func (f *fakeAPI) server(t *testing.T, status int, reply any, delay time.Duration) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		f.header = append(f.header, r.Header.Clone())
		f.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newAdvisor(url, model string, timeout time.Duration) *claude.Advisor {
	return claude.NewAdvisor(&claude.Config{APIKey: "test-key", BaseURL: url, Model: model, Timeout: timeout}, noop.NewTracerProvider().Tracer("test"))
}

func TestAdvisor_Suggest(t *testing.T) {
	t.Parallel()
	t.Run(`Given a fake Claude API that answers two candidates,
	when Suggest method is called,
	then it sends the photos, the cached catalogue and the schema, and returns the candidates`, func(t *testing.T) {
		t.Parallel()
		api := &fakeAPI{}
		answer := `{"candidates":[{"problem_id":"` + mildewID.String() + `","confidence":"high","reason":"Pols blanca.","check":"Frega-la."},` +
			`{"problem_id":"not-an-id","confidence":"low","reason":"x","check":"y"}]}`
		srv := api.server(t, http.StatusOK, message("end_turn", answer), 0)

		advice, err := newAdvisor(srv.URL, "", 0).Suggest(t.Context(), request())

		require.NoError(t, err)
		require.Equal(t, &app.DiagnosisAdvice{Model: "claude-opus-5-5", Candidates: []health.Candidate{
			{ProblemID: mildewID, Confidence: health.HighConfidence, Reason: "Pols blanca.", Check: "Frega-la."},
		}}, advice)
		require.Len(t, api.bodies, 1)
		body := api.bodies[0]
		require.Equal(t, "claude-opus-5-5", body["model"])
		require.Equal(t, "default", body["fallbacks"])
		require.Contains(t, api.header[0].Get("anthropic-beta"), "server-side-fallback-2026-07-01")
		require.Equal(t, "Bearer test-key", api.header[0].Get("Authorization"))
		require.Equal(t, map[string]any{"type": "adaptive"}, body["thinking"])
		config, ok := body["output_config"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "high", config["effort"])
		format, ok := config["format"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "json_schema", format["type"])
		system, ok := body["system"].([]any)
		require.True(t, ok)
		require.Len(t, system, 2)
		catalogue, ok := system[1].(map[string]any)
		require.True(t, ok)
		require.Equal(t, map[string]any{"type": "ephemeral"}, catalogue["cache_control"])
		require.Contains(t, catalogue["text"], mildewID.String()+" | Oïdi | fungus | Pols blanca a les fulles.")
		messages, ok := body["messages"].([]any)
		require.True(t, ok)
		content, ok := messages[0].(map[string]any)["content"].([]any)
		require.True(t, ok)
		require.Len(t, content, 5)
		image, ok := content[1].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "image", image["type"])
		require.Equal(t, map[string]any{"type": "base64", "media_type": "image/jpeg", "data": "anBlZy0x"}, image["source"])
		last, ok := content[4].(map[string]any)
		require.True(t, ok)
		require.Contains(t, last["text"], "Quercus suber (Alzina surera)")
		require.Contains(t, last["text"], "Month: December")
		require.Contains(t, last["text"], "in Catalan")
		require.NotContains(t, last["text"], "ruled out")
		require.NotContains(t, last["text"], "context")
	})

	t.Run(`Given a cheaper model with no server-side fallbacks,
	when Suggest method is called,
	then it sends neither the fallbacks nor their beta, and it lists the problems the owner ruled out and the owner's context`, func(t *testing.T) {
		t.Parallel()
		api := &fakeAPI{}
		srv := api.server(t, http.StatusOK, message("end_turn", `{"candidates":[]}`), 0)
		req := request()
		req.RuledOut = []uuid.UUID{thripsID}
		req.Context = "Repotted two weeks ago.\nFull sun."

		advice, err := newAdvisor(srv.URL, "claude-haiku-5-5", 0).Suggest(t.Context(), req)

		require.NoError(t, err)
		require.Empty(t, advice.Candidates)
		require.Equal(t, "claude-haiku-5-5", api.bodies[0]["model"])
		require.NotContains(t, api.bodies[0], "fallbacks")
		require.Empty(t, api.header[0].Get("anthropic-beta"))
		content, ok := api.bodies[0]["messages"].([]any)[0].(map[string]any)["content"].([]any)
		require.True(t, ok)
		last, ok := content[len(content)-1].(map[string]any)
		require.True(t, ok)
		require.Contains(t, last["text"], "ruled out these problems, do not suggest them: "+thripsID.String())
		require.Contains(t, last["text"], "(care, place, recent work): Repotted two weeks ago. Full sun.\n")
	})

	tests := []struct {
		name        string
		status      int
		reply       any
		delay       time.Duration
		expectedErr error
	}{
		{name: "a refusal", status: http.StatusOK, reply: message("refusal", ""), expectedErr: health.ErrSuggestionRefused},
		{name: "a truncated answer", status: http.StatusOK, reply: message("max_tokens", `{"candi`), expectedErr: health.ErrSuggestionFailed},
		{name: "an answer that is not JSON", status: http.StatusOK, reply: message("end_turn", "Oïdi"), expectedErr: health.ErrSuggestionFailed},
		{
			name: "an API error", status: http.StatusBadRequest,
			reply:       map[string]any{"type": "error", "error": map[string]any{"type": "invalid_request_error", "message": "bad"}},
			expectedErr: health.ErrSuggestionFailed,
		},
		{name: "a slow API", status: http.StatusOK, reply: message("end_turn", `{"candidates":[]}`), delay: 2 * time.Second, expectedErr: health.ErrSuggestionFailed},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Suggest method is called,
		then it returns the expected error`, func(t *testing.T) {
			t.Parallel()
			api := &fakeAPI{}
			srv := api.server(t, tt.status, tt.reply, tt.delay)

			_, err := newAdvisor(srv.URL, "", 300*time.Millisecond).Suggest(t.Context(), request())

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}
