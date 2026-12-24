package listener

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/go-core/cqs"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const trackTimeout = 5 * time.Second

type RejectedError struct {
	Status int
}

func (e RejectedError) Error() string {
	return fmt.Sprintf("ntfy returned status %d", e.Status)
}

type TrackFailures struct {
	publisher ReminderPublisher
	commands  cqs.CommandHandler
	tracer    trace.Tracer
}

func (t *TrackFailures) PublishReminder(ctx context.Context, r *Reminder) error {
	ctx, span := t.tracer.Start(ctx, "TrackFailures.PublishReminder", trace.WithAttributes(attribute.String("user.id", r.OwnerID.String())))
	defer span.End()
	published := t.publisher.PublishReminder(ctx, r)
	if errors.Is(published, context.Canceled) {
		span.SetStatus(codes.Error, published.Error())
		return published
	}
	trackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), trackTimeout)
	defer cancel()
	_, err := t.commands.Handle(trackCtx, outcomeCmd(r, published))
	if err != nil {
		span.RecordError(err)
	}
	if published != nil {
		span.SetStatus(codes.Error, published.Error())
		return errors.Join(published, err)
	}
	span.SetStatus(codes.Ok, "reminder published")
	return nil
}

func outcomeCmd(r *Reminder, published error) cqs.Command {
	if published == nil {
		return app.ClearReminderFailureCmd{OwnerID: r.OwnerID}
	}
	reason := alert.Unreachable
	if _, rejected := errors.AsType[RejectedError](published); rejected {
		reason = alert.Rejected
	}
	return app.RecordReminderFailureCmd{OwnerID: r.OwnerID, Topic: r.Topic, Reason: reason, At: time.Now()}
}

func NewTrackFailures(publisher ReminderPublisher, commands cqs.CommandHandler, tracer trace.Tracer) *TrackFailures {
	return &TrackFailures{publisher: publisher, commands: commands, tracer: tracer}
}
