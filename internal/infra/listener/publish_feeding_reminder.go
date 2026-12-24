package listener

import (
	"context"
	"strconv"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/event"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type PublishFeedingReminder struct {
	publisher ReminderPublisher
	bundle    *i18n.Bundle
	publicURL string
	tracer    trace.Tracer
}

func (p *PublishFeedingReminder) Listen(ctx context.Context, ev event.Event) error {
	ctx, span := p.tracer.Start(ctx, "PublishFeedingReminder")
	defer span.End()
	due, ok := ev.(app.FeedingReminderDue)
	if !ok {
		err := InvalidEventError{expected: app.FeedingReminderDueEventName, had: ev.EventName()}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(attribute.String("plan.id", due.Plan.ID.String()))
	if err := p.publisher.PublishReminder(ctx, p.reminder(&due)); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetStatus(codes.Ok, "feeding plan reminder published")
	return nil
}

func (p *PublishFeedingReminder) reminder(due *app.FeedingReminderDue) *Reminder {
	localizer := p.bundle.Localizer(due.Locale, "")
	s := due.Plan
	var name string
	var year, week int
	if s.Plan != nil {
		name, year, week = s.Plan.Name, s.Plan.Year, s.Plan.Week
	}
	header := "**" + escape(localizer.T("reminder.plan_week", week)) + "**  \n" + localizer.T("reminder.plan_trees", len(s.Trees))
	s.Species, s.Trees = nil, nil
	r := &Reminder{OwnerID: due.OwnerID, Topic: due.Topic, Title: firstPrefix + name, Body: header + "  \n" + reminderBody(localizer, &s), PlanID: s.ID}
	if p.publicURL != "" {
		r.Click = strings.TrimRight(p.publicURL, "/") + "/plans/" + s.ID.String() + "?year=" + strconv.Itoa(year)
		r.OpenLabel = localizer.T("reminder.open")
	}
	return r
}

func NewPublishFeedingReminder(publisher ReminderPublisher, bundle *i18n.Bundle, publicURL string, tracer trace.Tracer) *PublishFeedingReminder {
	return &PublishFeedingReminder{publisher: publisher, bundle: bundle, publicURL: publicURL, tracer: tracer}
}
