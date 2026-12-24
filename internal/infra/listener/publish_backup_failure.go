package listener

import (
	"context"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/event"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type PublishBackupFailure struct {
	publisher ReminderPublisher
	bundle    *i18n.Bundle
	publicURL string
	tracer    trace.Tracer
}

func (p *PublishBackupFailure) Listen(ctx context.Context, ev event.Event) error {
	ctx, span := p.tracer.Start(ctx, "PublishBackupFailure")
	defer span.End()
	failed, ok := ev.(app.BackupFailed)
	if !ok {
		err := InvalidEventError{expected: app.BackupFailedEventName, had: ev.EventName()}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(attribute.String("user.id", failed.OwnerID.String()))
	if !failed.First || failed.Topic == "" {
		span.SetStatus(codes.Ok, "backup failure not published")
		return nil
	}
	localizer := p.bundle.Localizer(failed.Locale, "")
	r := &Reminder{
		OwnerID: failed.OwnerID, Topic: failed.Topic, Title: firstPrefix + localizer.T("backup.failed_title"), Body: localizer.T("backup.reason." + failed.Reason),
	}
	if p.publicURL != "" {
		r.Click, r.OpenLabel = strings.TrimRight(p.publicURL, "/")+"/profile#backup", localizer.T("reminder.open")
	}
	if err := p.publisher.PublishReminder(ctx, r); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetStatus(codes.Ok, "backup failure published")
	return nil
}

func NewPublishBackupFailure(publisher ReminderPublisher, bundle *i18n.Bundle, publicURL string, tracer trace.Tracer) *PublishBackupFailure {
	return &PublishBackupFailure{publisher: publisher, bundle: bundle, publicURL: publicURL, tracer: tracer}
}
