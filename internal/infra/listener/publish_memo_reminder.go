package listener

import (
	"context"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type PublishMemoReminder struct {
	publisher ReminderPublisher
	bundle    *i18n.Bundle
	publicURL string
	tracer    trace.Tracer
}

func (p *PublishMemoReminder) Listen(ctx context.Context, ev event.Event) error {
	ctx, span := p.tracer.Start(ctx, "PublishMemoReminder")
	defer span.End()
	due, ok := ev.(app.MemoReminderDue)
	if !ok {
		err := InvalidEventError{expected: app.MemoReminderDueEventName, had: ev.EventName()}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(attribute.String("memo.id", due.Memo.ID.String()))
	if err := p.publisher.PublishReminder(ctx, p.reminder(&due)); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetStatus(codes.Ok, "memo reminder published")
	return nil
}

func (p *PublishMemoReminder) reminder(due *app.MemoReminderDue) *Reminder {
	localizer := p.bundle.Localizer(due.Locale, "")
	m := &due.Memo
	r := &Reminder{OwnerID: due.OwnerID, Topic: due.Topic, Title: firstPrefix + m.Title, Body: memoReminderBody(localizer, m), MemoID: m.ID}
	if p.publicURL != "" {
		r.Click, r.OpenLabel = strings.TrimRight(p.publicURL, "/")+"/reminders/"+m.ID.String(), localizer.T("reminder.open")
	}
	return r
}

func memoReminderBody(localizer i18n.Localizer, m *app.MemoView) string {
	chip := localizer.T("memos.chip")
	if m.CaseID != uuid.Nil {
		chip += " · " + localizer.T("works.case_chip")
	}
	lines := []string{"**" + chip + "**"}
	if names := refNames(m.Trees); names != "" {
		lines = append(lines, localizer.T("reminder.trees", escape(names)))
	}
	body := strings.Join(lines, "  \n")
	if m.Notes != "" {
		body += "\n\n" + strings.ReplaceAll(escape(m.Notes), "\n", "  \n")
	}
	return body + "\n\n_" + localizer.T("reminder.memo_due", dueDate(localizer.Locale(), m.DueOn)) + "_"
}

func NewPublishMemoReminder(publisher ReminderPublisher, bundle *i18n.Bundle, publicURL string, tracer trace.Tracer) *PublishMemoReminder {
	return &PublishMemoReminder{publisher: publisher, bundle: bundle, publicURL: publicURL, tracer: tracer}
}
