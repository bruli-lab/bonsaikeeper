package ntfy

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	retryDelay      = 5 * time.Second
	idleTimeout     = 2 * time.Minute
	maxMessageBytes = 1 << 20
	messageEvent    = "message"
	sinceAll        = "all"
)

var errStreamClosed = errors.New("ntfy stream closed")

type streamMessage struct {
	ID      string `json:"id"`
	Time    int64  `json:"time"`
	Event   string `json:"event"`
	Message string `json:"message"`
}

type Subscriber struct {
	user      string
	password  string
	streamURL *url.URL
	bus       cqs.CommandHandler
	tracer    trace.Tracer
	log       *slog.Logger
	client    *http.Client
	lastID    string
}

func (s *Subscriber) Run(ctx context.Context) {
	for {
		err := s.subscribe(ctx)
		if ctx.Err() != nil {
			return
		}
		s.log.WarnContext(ctx, "Actions subscription interrupted, reconnecting", "err", err, "retry_in", retryDelay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryDelay):
		}
	}
}

func (s *Subscriber) subscribe(ctx context.Context) error {
	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	since := sinceAll
	if s.lastID != "" {
		since = s.lastID
	}
	streamURL := *s.streamURL
	streamURL.RawQuery = url.Values{"since": {since}}.Encode()
	req, err := http.NewRequestWithContext(connCtx, http.MethodGet, streamURL.String(), http.NoBody)
	if err != nil {
		return fmt.Errorf("failed to create subscription request: %w", err)
	}
	req.SetBasicAuth(s.user, s.password)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to subscribe to actions: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ntfy returned status %d subscribing to actions", resp.StatusCode)
	}
	s.log.InfoContext(ctx, "Subscribed to actions", "since", since)

	idle := time.AfterFunc(idleTimeout, cancel)
	defer idle.Stop()
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxMessageBytes)
	for scanner.Scan() {
		idle.Reset(idleTimeout)
		var msg streamMessage
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			s.log.WarnContext(ctx, "Ignoring invalid ntfy stream line", "err", err)
			continue
		}
		if msg.Event != messageEvent {
			continue
		}
		s.handle(ctx, msg)
		s.lastID = msg.ID
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("failed to read actions stream: %w", err)
	}
	return errStreamClosed
}

func (s *Subscriber) handle(ctx context.Context, msg streamMessage) {
	ctx, span := s.tracer.Start(ctx, "Subscriber.handle", trace.WithAttributes(attribute.String("ntfy.message.id", msg.ID)))
	defer span.End()
	action, err := decodeAction(msg.Message)
	if err != nil {
		_ = recordError(span, err)
		s.log.WarnContext(ctx, "Ignoring invalid action", "message_id", msg.ID, "err", err)
		return
	}
	span.SetAttributes(attribute.String("schedule.id", action.ScheduleID.String()), attribute.String("action", string(action.Kind)))
	at := time.Unix(msg.Time, 0)
	var cmd cqs.Command = app.DoScheduleCmd{ID: action.ScheduleID, OwnerID: action.OwnerID, ApplicationID: uuid.New(), ExpectedDueOn: action.DueOn, At: at}
	if action.Kind == ActionPostpone {
		cmd = app.PostponeScheduleCmd{ID: action.ScheduleID, OwnerID: action.OwnerID, ExpectedDueOn: action.DueOn, At: at}
	}
	logArgs := []any{"schedule_id", action.ScheduleID, "action", action.Kind, "due_on", action.DueOn}
	if _, err = s.bus.Handle(ctx, cmd); err != nil {
		_ = recordError(span, err)
		if skippable(err) {
			s.log.InfoContext(ctx, "Skipping action", append(logArgs, "reason", err.Error())...)
			return
		}
		s.log.ErrorContext(ctx, "Error applying action", append(logArgs, "err", err)...)
		return
	}
	s.log.InfoContext(ctx, "Action applied", logArgs...)
	span.SetStatus(codes.Ok, "action applied")
}

func skippable(err error) bool {
	return errors.Is(err, care.ErrReminderOutdated) || errors.Is(err, care.ErrScheduleNotFound)
}

func NewSubscriber(opts *Options, bus cqs.CommandHandler, tracer trace.Tracer, log *slog.Logger) (*Subscriber, error) {
	serverURL, err := url.Parse(opts.URL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse subscriber url: %w", err)
	}
	return &Subscriber{
		user:      opts.User,
		password:  opts.Password,
		streamURL: serverURL.JoinPath(opts.ActionsTopic, "json"),
		bus:       bus,
		tracer:    tracer,
		log:       log,
		client:    &http.Client{},
	}, nil
}
