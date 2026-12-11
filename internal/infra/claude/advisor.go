package claude

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	DefaultBaseURL = "https://api.anthropic.com"
	DefaultModel   = "claude-opus-5-5"
	DefaultEffort  = "high"
	DefaultTimeout = 90 * time.Second
	maxTokens      = 16000
)

var fallbackModels = []string{"claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5", "claude-fable-5-2", "claude-fable-5-1"}

const instructions = `You help a bonsai keeper find out what is wrong with one or more of their trees, from photos of the trees and the owner's notes. You only
suggest: the owner checks and decides.

Choose only problems from the owner's catalogue below and name each one by its id. Return from 0 to 3 candidates, the most likely first.
Return no candidates when the photos and notes do not point to any problem of the catalogue or there is not enough to tell. Many problems
(mites, root rot, damage from sun, frost or watering) cannot be told apart from a photo alone: then prefer a low confidence and say what to
check rather than guessing.

For each candidate:
- confidence: "high" only when the signs are clearly visible and specific to that problem; "medium" when the signs fit but other problems
look alike; "low" when it is a possibility worth checking.
- reason: what you see in the photos or read in the notes that points to it, in one or two short sentences.
- check: what the owner should look at or do to confirm it, in one or two short sentences.

Take into account the species, the parts affected, how long ago it was noticed and the month (season in the northern hemisphere,
Mediterranean climate). Write reason and check in the language the case asks for.`

const outputSchema = `{
  "type": "object",
  "properties": {
    "candidates": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "problem_id": {"type": "string"},
          "confidence": {"type": "string", "enum": ["low", "medium", "high"]},
          "reason": {"type": "string"},
          "check": {"type": "string"}
        },
        "required": ["problem_id", "confidence", "reason", "check"],
        "additionalProperties": false
      }
    }
  },
  "required": ["candidates"],
  "additionalProperties": false
}`

var languages = map[string]string{"ca": "Catalan", "en": "English"}

type Config struct {
	APIKey  string
	BaseURL string
	Model   string
	Effort  string
	Timeout time.Duration
}

type Advisor struct {
	client  anthropic.Client
	model   string
	effort  string
	timeout time.Duration
	tracer  trace.Tracer
}

func NewAdvisor(cfg *Config, tracer trace.Tracer) *Advisor {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	opts := []option.RequestOption{option.WithAPIKey(cfg.APIKey), option.WithBaseURL(baseURL), option.WithMaxRetries(1)}
	a := &Advisor{client: anthropic.NewClient(opts...), model: cfg.Model, effort: cfg.Effort, timeout: cfg.Timeout, tracer: tracer}
	if a.model == "" {
		a.model = DefaultModel
	}
	if a.effort == "" {
		a.effort = DefaultEffort
	}
	if a.timeout <= 0 {
		a.timeout = DefaultTimeout
	}
	return a
}

type answer struct {
	Candidates []struct {
		ProblemID  string `json:"problem_id"`
		Confidence string `json:"confidence"`
		Reason     string `json:"reason"`
		Check      string `json:"check"`
	} `json:"candidates"`
}

func (a *Advisor) Suggest(ctx context.Context, req *app.DiagnosisRequest) (*app.DiagnosisAdvice, error) {
	ctx, span := a.tracer.Start(ctx, "ClaudeAdvisor.Suggest", trace.WithAttributes(
		attribute.String("claude.model", a.model), attribute.String("claude.effort", a.effort), attribute.Int("diagnosis.photos", len(req.Photos)),
	))
	defer span.End()
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	resp, err := a.client.Beta.Messages.New(ctx, a.params(req))
	if err != nil {
		return nil, recordError(span, fmt.Errorf("%w: %w", health.ErrSuggestionFailed, err))
	}
	span.SetAttributes(
		attribute.String("claude.served_model", resp.Model),
		attribute.String("claude.stop_reason", string(resp.StopReason)),
		attribute.Int64("usage.input_tokens", resp.Usage.InputTokens),
		attribute.Int64("usage.output_tokens", resp.Usage.OutputTokens),
		attribute.Int64("usage.cache_read_input_tokens", resp.Usage.CacheReadInputTokens),
		attribute.Int64("usage.cache_creation_input_tokens", resp.Usage.CacheCreationInputTokens),
	)
	switch resp.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return nil, recordError(span, health.ErrSuggestionRefused)
	case anthropic.BetaStopReasonEndTurn:
	default:
		return nil, recordError(span, fmt.Errorf("%w: stop reason %s", health.ErrSuggestionFailed, resp.StopReason))
	}
	var text strings.Builder
	for i := range resp.Content {
		if b, ok := resp.Content[i].AsAny().(anthropic.BetaTextBlock); ok {
			_, _ = text.WriteString(b.Text)
		}
	}
	var parsed answer
	if err = json.Unmarshal([]byte(text.String()), &parsed); err != nil {
		return nil, recordError(span, fmt.Errorf("%w: %w", health.ErrSuggestionFailed, err))
	}
	advice := &app.DiagnosisAdvice{Model: resp.Model}
	for _, c := range parsed.Candidates {
		id, err := uuid.Parse(c.ProblemID)
		if err != nil {
			continue
		}
		advice.Candidates = append(advice.Candidates, health.Candidate{
			ProblemID: id, Confidence: health.Confidence(c.Confidence), Reason: c.Reason, Check: c.Check,
		})
	}
	span.SetAttributes(attribute.Int("diagnosis.candidates", len(advice.Candidates)))
	span.SetStatus(codes.Ok, "diagnosis suggested")
	return advice, nil
}

func (a *Advisor) params(req *app.DiagnosisRequest) anthropic.BetaMessageNewParams {
	content := make([]anthropic.BetaContentBlockParamUnion, 0, 2*len(req.Photos)+1)
	for i, p := range req.Photos {
		content = append(content,
			anthropic.NewBetaTextBlock(fmt.Sprintf("Photo %d, taken on %s:", i+1, p.TakenOn)),
			anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{
				Data: base64.StdEncoding.EncodeToString(p.JPEG), MediaType: anthropic.BetaBase64ImageSourceMediaTypeImageJPEG,
			}),
		)
	}
	content = append(content, anthropic.NewBetaTextBlock(caseText(req)))
	params := anthropic.BetaMessageNewParams{
		Model:     a.model,
		MaxTokens: maxTokens,
		System: []anthropic.BetaTextBlockParam{
			{Text: instructions},
			{Text: catalogText(req.Problems), CacheControl: anthropic.NewBetaCacheControlEphemeralParam()},
		},
		Thinking: anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffort(a.effort),
			Format: anthropic.BetaJSONOutputFormatParam{Schema: json.RawMessage(outputSchema)},
		},
		Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(content...)},
	}
	if supportsFallbacks(a.model) {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	return params
}

func supportsFallbacks(model string) bool {
	return slices.Contains(fallbackModels, model)
}

func catalogText(problems []app.DiagnosisProblem) string {
	var b strings.Builder
	_, _ = b.WriteString("Catalogue (id | name | kind | how to recognise it):\n")
	for _, p := range problems {
		_, _ = fmt.Fprintf(&b, "%s | %s | %s | %s\n", p.ID, p.Name, p.Kind, oneLine(p.Signs))
	}
	return b.String()
}

func caseText(req *app.DiagnosisRequest) string {
	var b strings.Builder
	_, _ = b.WriteString("The case:\n")
	species := make([]string, 0, len(req.Trees))
	for _, t := range req.Trees {
		species = append(species, fmt.Sprintf("%s (%s)", t.ScientificName, t.SpeciesName))
	}
	_, _ = fmt.Fprintf(&b, "- Trees: %s\n", strings.Join(species, ", "))
	if len(req.Parts) > 0 {
		_, _ = fmt.Fprintf(&b, "- Parts affected: %s\n", strings.Join(req.Parts, ", "))
	}
	if req.Symptoms != "" {
		_, _ = fmt.Fprintf(&b, "- What the owner sees: %s\n", req.Symptoms)
	}
	_, _ = fmt.Fprintf(&b, "- Noticed %d days ago\n- Month: %s\n", req.DaysSince, req.Month)
	if req.Context != "" {
		_, _ = fmt.Fprintf(&b, "- What the owner says about the trees' context (care, place, recent work): %s\n", oneLine(req.Context))
	}
	if len(req.RuledOut) > 0 {
		ids := make([]string, 0, len(req.RuledOut))
		for _, id := range req.RuledOut {
			ids = append(ids, id.String())
		}
		_, _ = fmt.Fprintf(&b, "- The owner has already ruled out these problems, do not suggest them: %s\n", strings.Join(ids, ", "))
	}
	language, ok := languages[req.Locale]
	if !ok {
		language = "English"
	}
	_, _ = fmt.Fprintf(&b, "Write reason and check in %s.", language)
	return b.String()
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func recordError(span trace.Span, err error) error {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return err
}
