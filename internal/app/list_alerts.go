package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListAlertsQueryName = "list_alerts"

type ListAlertsQuery struct {
	OwnerID uuid.UUID
	Locale  string
	At      time.Time
}

func (ListAlertsQuery) Name() string {
	return ListAlertsQueryName
}

type ListAlerts struct {
	reader alertReader
	tracer trace.Tracer
}

func (l *ListAlerts) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListAlerts")
	defer span.End()
	q, ok := query.(ListAlertsQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListAlertsQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	found, err := l.reader.find(ctx, q.OwnerID, q.At, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	view := found.view()
	span.SetAttributes(attribute.Int("alerts.active", len(view.Active)), attribute.Int("alerts.dismissed", len(view.Dismissed)))
	span.SetStatus(codes.Ok, "alerts listed")
	return view, nil
}

func NewListAlerts(users UserRepository, facts AlertFactsReader, dismissed DismissedAlertRepository, tracer trace.Tracer) *ListAlerts {
	return &ListAlerts{reader: alertReader{users: users, facts: facts, dismissed: dismissed}, tracer: tracer}
}
