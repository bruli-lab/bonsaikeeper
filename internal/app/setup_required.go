package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SetupRequiredQueryName = "setup_required"

type SetupRequiredQuery struct{}

func (SetupRequiredQuery) Name() string {
	return SetupRequiredQueryName
}

type SetupRequired struct {
	users  UserRepository
	tracer trace.Tracer
}

func (s SetupRequired) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := s.tracer.Start(ctx, "SetupRequired")
	defer span.End()
	if _, ok := query.(SetupRequiredQuery); !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(SetupRequiredQueryName, query.Name()))
	}
	count, err := s.users.Count(ctx)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("users.count", count))
	span.SetStatus(codes.Ok, "setup checked")
	return count == 0, nil
}

func NewSetupRequired(users UserRepository, tracer trace.Tracer) *SetupRequired {
	return &SetupRequired{users: users, tracer: tracer}
}
