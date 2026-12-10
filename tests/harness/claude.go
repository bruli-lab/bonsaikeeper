//go:build functional

package harness

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type ClaudeCall struct {
	APIKey string
	Images int
	System string
	Text   string
}

type FakeClaude struct {
	URL     string
	problem string
	mu      sync.Mutex
	calls   []ClaudeCall
}

func StartFakeClaude(t *testing.T, problem string) *FakeClaude {
	t.Helper()
	f := &FakeClaude{problem: problem}
	srv := httptest.NewServer(http.HandlerFunc(f.messages))
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

func (f *FakeClaude) Calls() []ClaudeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ClaudeCall(nil), f.calls...)
}

type fakeRequest struct {
	Model  string `json:"model"`
	System []struct {
		Text string `json:"text"`
	} `json:"system"`
	Messages []struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"messages"`
}

func (f *FakeClaude) messages(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var req fakeRequest
	if err := json.Unmarshal(raw, &req); err != nil || r.URL.Path != "/v1/messages" {
		http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"bad request"}}`, http.StatusBadRequest)
		return
	}
	call := ClaudeCall{APIKey: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
	for _, s := range req.System {
		call.System += s.Text
	}
	for _, m := range req.Messages {
		for _, c := range m.Content {
			if c.Type == "image" {
				call.Images++
			}
			call.Text += c.Text
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
	answer, _ := json.Marshal(map[string]any{"candidates": f.candidates(call.System)})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "msg_fake", "type": "message", "role": "assistant", "model": req.Model, "stop_reason": "end_turn",
		"content": []map[string]any{{"type": "text", "text": string(answer)}},
		"usage":   map[string]any{"input_tokens": 100, "output_tokens": 50},
	})
}

func (f *FakeClaude) candidates(system string) []map[string]string {
	for line := range strings.SplitSeq(system, "\n") {
		fields := strings.Split(line, " | ")
		if len(fields) >= 2 && fields[1] == f.problem {
			return []map[string]string{{
				"problem_id": fields[0], "confidence": "medium", "reason": "White powder on the new shoots.", "check": "Rub a shoot: the powder wipes off.",
			}}
		}
	}
	return []map[string]string{}
}
