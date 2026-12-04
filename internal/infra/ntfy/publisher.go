package ntfy

import (
	"bytes"
	"context"
	"encoding/base64"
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
	Actions  []button `json:"actions"`
}

type button struct {
	Action  string            `json:"action"`
	Label   string            `json:"label"`
	URL     string            `json:"url"`
	Method  string            `json:"method,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	Clear   bool              `json:"clear,omitempty"`
}

type Options struct {
	URL          string
	PublicURL    string
	User         string
	Password     string
	ActionToken  string
	ActionsTopic string
}

type Publisher struct {
	user        string
	password    string
	serverURL   *url.URL
	actionsURL  string
	actionsAuth string
	tracer      trace.Tracer
	client      *http.Client
}

func (p *Publisher) PublishReminder(ctx context.Context, r *listener.Reminder) error {
	ctx, span := p.tracer.Start(ctx, "Publisher.PublishReminder", trace.WithAttributes(
		attribute.String("schedule.id", r.ScheduleID.String()), attribute.String("planned_work.id", r.PlannedWorkID.String()),
	))
	defer span.End()
	action := Action{ScheduleID: r.ScheduleID, PlannedWorkID: r.PlannedWorkID, OwnerID: r.OwnerID, DueOn: r.DueOn}
	done, postpone := action, action
	done.Kind, postpone.Kind = ActionDone, ActionPostpone
	msg := message{
		Topic: r.Topic, Title: r.Title, Message: r.Body, Markdown: true, Priority: defaultPriority, Click: r.Click,
		Actions: []button{p.button(r.DoneLabel, &done), p.button(r.PostponeLabel, &postpone)},
	}
	if r.Click != "" {
		msg.Actions = append(msg.Actions, button{Action: "view", Label: r.OpenLabel, URL: r.Click})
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
	if resp.StatusCode >= http.StatusMultipleChoices {
		return recordError(span, fmt.Errorf("ntfy returned status %d", resp.StatusCode))
	}
	span.SetStatus(codes.Ok, "reminder published")
	return nil
}

func (p *Publisher) button(label string, action *Action) button {
	return button{
		Action:  "http",
		Label:   label,
		URL:     p.actionsURL,
		Method:  http.MethodPost,
		Headers: map[string]string{"Authorization": p.actionsAuth},
		Body:    action.encode(),
		Clear:   true,
	}
}

func recordError(span trace.Span, err error) error {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return err
}

func authorization(user, password, token string) string {
	if token != "" {
		return "Bearer " + token
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

func NewPublisher(opts *Options, tracer trace.Tracer) (*Publisher, error) {
	serverURL, err := url.Parse(opts.URL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse publisher url: %w", err)
	}
	actionsBase := serverURL
	if opts.PublicURL != "" {
		if actionsBase, err = url.Parse(opts.PublicURL); err != nil {
			return nil, fmt.Errorf("failed to parse public url: %w", err)
		}
	}
	return &Publisher{
		user:        opts.User,
		password:    opts.Password,
		serverURL:   serverURL,
		actionsURL:  actionsBase.JoinPath(opts.ActionsTopic).String(),
		actionsAuth: authorization(opts.User, opts.Password, opts.ActionToken),
		tracer:      tracer,
		client:      &http.Client{Timeout: requestTimeout},
	}, nil
}
