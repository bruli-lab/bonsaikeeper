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

const CountAlertsQueryName = "count_alerts"

type CountAlertsQuery struct {
	OwnerID uuid.UUID
	At      time.Time
}

func (CountAlertsQuery) Name() string {
	return CountAlertsQueryName
}

type CountAlerts struct {
	reader alertReader
	tracer trace.Tracer
}

func (c *CountAlerts) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := c.tracer.Start(ctx, "CountAlerts")
	defer span.End()
	q, ok := query.(CountAlertsQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(CountAlertsQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	found, err := c.reader.find(ctx, q.OwnerID, q.At, "")
	if err != nil {
		return nil, recordError(span, err)
	}
	count := found.active()
	span.SetAttributes(attribute.Int("alerts.active", count))
	span.SetStatus(codes.Ok, "alerts counted")
	return count, nil
}

func NewCountAlerts(users UserRepository, facts AlertFactsReader, dismissed DismissedAlertRepository, tracer trace.Tracer) *CountAlerts {
	return &CountAlerts{reader: alertReader{users: users, facts: facts, dismissed: dismissed}, tracer: tracer}
}
