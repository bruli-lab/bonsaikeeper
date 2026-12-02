package listener

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	firstPrefix  = "🌱 "
	repeatPrefix = "🔁 "
)

type InvalidEventError struct {
	expected, had string
}

func (e InvalidEventError) Error() string {
	return fmt.Sprintf("invalid event, expected %q but found %q", e.expected, e.had)
}

type PublishReminder struct {
	publisher ReminderPublisher
	bundle    *i18n.Bundle
	publicURL string
	tracer    trace.Tracer
}

func (p *PublishReminder) Listen(ctx context.Context, ev event.Event) error {
	ctx, span := p.tracer.Start(ctx, "PublishReminder")
	defer span.End()
	due, ok := ev.(app.ReminderDue)
	if !ok {
		err := InvalidEventError{expected: app.ReminderDueEventName, had: ev.EventName()}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(attribute.String("schedule.id", due.Schedule.ID.String()), attribute.Bool("reminder.repeated", due.Repeated))
	if err := p.publisher.PublishReminder(ctx, p.reminder(&due)); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetStatus(codes.Ok, "reminder published")
	return nil
}

func (p *PublishReminder) reminder(due *app.ReminderDue) *Reminder {
	localizer := p.bundle.Localizer(due.Locale, "")
	s := &due.Schedule
	title := firstPrefix + s.Products.Names()
	if due.Repeated {
		title = repeatPrefix + s.Products.Names()
	}
	r := &Reminder{
		Topic: due.Topic, Title: title, Body: reminderBody(localizer, s), ScheduleID: s.ID, OwnerID: due.OwnerID, DueOn: s.DueOn,
		DoneLabel: localizer.T("reminder.done"), PostponeLabel: localizer.T("reminder.postpone"),
	}
	if p.publicURL != "" {
		r.Click, r.OpenLabel = strings.TrimRight(p.publicURL, "/")+"/schedules/"+s.ID.String(), localizer.T("reminder.open")
	}
	return r
}

func reminderBody(localizer i18n.Localizer, s *app.ScheduleView) string {
	var lines []string
	if s.CaseID != uuid.Nil {
		lines = append(lines, "**"+localizer.T("care.treatment")+"**")
	}
	method := localizer.T("product.method." + s.Method)
	if len(s.Products) == 1 && s.Products[0].Dose != "" {
		method += " · " + s.Products[0].Dose
	}
	lines = append(lines, escape(method))
	if len(s.Products) > 1 {
		for _, p := range s.Products {
			line := p.Name
			if p.Dose != "" {
				line += " · " + p.Dose
			}
			lines = append(lines, escape(line))
		}
	}
	if r := s.Recipe; r != nil {
		lines = append(lines, escape(localizer.T("recipe.title", localizer.Num(r.MixMl), localizer.Num(r.WaterLitres))))
		for _, item := range r.Items {
			lines = append(lines, escape("· "+item.Name+": "+localizer.Num(item.Amount)+" "+item.Unit))
		}
		lines = append(lines, escape("· "+localizer.T("recipe.water")+": "+localizer.Num(r.WaterMl)+" ml"))
	}
	if names := refNames(s.Species); names != "" {
		lines = append(lines, localizer.T("reminder.species", escape(names)))
	}
	if names := refNames(s.Trees); names != "" {
		lines = append(lines, localizer.T("reminder.trees", escape(names)))
	}
	body := strings.Join(lines, "  \n")
	if s.Notes != "" {
		body += "\n\n" + strings.ReplaceAll(escape(s.Notes), "\n", "  \n")
	}
	return body + "\n\n_" + localizer.T("reminder.due", dueDate(localizer.Locale(), s.DueOn)) + "_"
}

func refNames(refs []app.NamedRef) string {
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, ref.Name)
	}
	return strings.Join(names, ", ")
}

func dueDate(locale, value string) string {
	d, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return value
	}
	if locale == "en" {
		return d.Format("Mon, Jan 2")
	}
	return d.Format("02/01/2006")
}

func escape(value string) string {
	return markdownEscaper.Replace(value)
}

var markdownEscaper = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "`", "\\`", "#", `\#`)

func NewPublishReminder(publisher ReminderPublisher, bundle *i18n.Bundle, publicURL string, tracer trace.Tracer) *PublishReminder {
	return &PublishReminder{publisher: publisher, bundle: bundle, publicURL: publicURL, tracer: tracer}
}
