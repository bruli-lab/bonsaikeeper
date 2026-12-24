package ntfy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	defaultPriority = 4
	requestTimeout  = 10 * time.Second
)

type message struct {
	Topic    string   `json:"topic"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	Markdown bool     `json:"markdown"`
	Priority int      `json:"priority"`
	Click    string   `json:"click,omitempty"`
	Actions  []button `json:"actions,omitempty"`
}

type button struct {
	Action string `json:"action"`
	Label  string `json:"label"`
	URL    string `json:"url"`
}

type Options struct {
	URL      string
	User     string
	Password string
}

type Publisher struct {
	user      string
	password  string
	serverURL *url.URL
	tracer    trace.Tracer
	client    *http.Client
}

func (p *Publisher) PublishReminder(ctx context.Context, r *listener.Reminder) error {
	ctx, span := p.tracer.Start(ctx, "Publisher.PublishReminder", trace.WithAttributes(
		attribute.String("schedule.id", r.ScheduleID.String()), attribute.String("planned_work.id", r.PlannedWorkID.String()),
		attribute.String("memo.id", r.MemoID.String()), attribute.String("plan.id", r.PlanID.String()),
	))
	defer span.End()
	msg := message{Topic: r.Topic, Title: r.Title, Message: r.Body, Markdown: true, Priority: defaultPriority, Click: r.Click}
	if r.Click != "" {
		msg.Actions = []button{{Action: "view", Label: r.OpenLabel, URL: r.Click}}
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to marshal message: %w", err))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.serverURL.String(), bytes.NewReader(payload))
	if err != nil {
		return recordError(span, fmt.Errorf("failed to create request: %w", err))
	}
	req.SetBasicAuth(p.user, p.password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to publish message: %w", err))
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError && resp.StatusCode != http.StatusTooManyRequests {
		return recordError(span, listener.RejectedError{Status: resp.StatusCode})
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		return recordError(span, fmt.Errorf("ntfy returned status %d", resp.StatusCode))
	}
	span.SetStatus(codes.Ok, "reminder published")
	return nil
}

func recordError(span trace.Span, err error) error {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return err
}

func NewPublisher(opts *Options, tracer trace.Tracer) (*Publisher, error) {
	serverURL, err := url.Parse(opts.URL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse publisher url: %w", err)
	}
	return &Publisher{
		user:      opts.User,
		password:  opts.Password,
		serverURL: serverURL,
		tracer:    tracer,
		client:    &http.Client{Timeout: requestTimeout},
	}, nil
}
