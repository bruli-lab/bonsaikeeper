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

type PublishWorkReminder struct {
	publisher ReminderPublisher
	bundle    *i18n.Bundle
	publicURL string
	tracer    trace.Tracer
}

func (p *PublishWorkReminder) Listen(ctx context.Context, ev event.Event) error {
	ctx, span := p.tracer.Start(ctx, "PublishWorkReminder")
	defer span.End()
	due, ok := ev.(app.WorkReminderDue)
	if !ok {
		err := InvalidEventError{expected: app.WorkReminderDueEventName, had: ev.EventName()}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(attribute.String("planned_work.id", due.Work.ID.String()), attribute.Bool("reminder.repeated", due.Repeated))
	if err := p.publisher.PublishReminder(ctx, p.reminder(&due)); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetStatus(codes.Ok, "work reminder published")
	return nil
}

func (p *PublishWorkReminder) reminder(due *app.WorkReminderDue) *Reminder {
	localizer := p.bundle.Localizer(due.Locale, "")
	w := &due.Work
	kind := localizer.T("works.kind." + w.Kind)
	title := firstPrefix + kind
	if due.Repeated {
		title = repeatPrefix + kind
	}
	r := &Reminder{
		Topic: due.Topic, Title: title, Body: workReminderBody(localizer, w), PlannedWorkID: w.ID, OwnerID: due.OwnerID, DueOn: w.On,
		DoneLabel: localizer.T("reminder.done"), PostponeLabel: localizer.T("reminder.postpone"),
	}
	if p.publicURL != "" {
		r.Click, r.OpenLabel = strings.TrimRight(p.publicURL, "/")+"/planned-works/"+w.ID.String(), localizer.T("reminder.open")
	}
	return r
}

func workReminderBody(localizer i18n.Localizer, w *app.WorkView) string {
	chip := localizer.T("works.chip")
	if w.CaseID != uuid.Nil {
		chip += " · " + localizer.T("works.case_chip")
	}
	lines := []string{"**" + chip + "**"}
	if names := refNames(w.Trees); names != "" {
		lines = append(lines, localizer.T("reminder.trees", escape(names)))
	}
	body := strings.Join(lines, "  \n")
	if w.Notes != "" {
		body += "\n\n" + strings.ReplaceAll(escape(w.Notes), "\n", "  \n")
	}
	return body + "\n\n_" + localizer.T("reminder.work_due", dueDate(localizer.Locale(), w.On)) + "_"
}

func NewPublishWorkReminder(publisher ReminderPublisher, bundle *i18n.Bundle, publicURL string, tracer trace.Tracer) *PublishWorkReminder {
	return &PublishWorkReminder{publisher: publisher, bundle: bundle, publicURL: publicURL, tracer: tracer}
}
