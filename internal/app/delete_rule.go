package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DeleteRuleCmdName = "delete_rule"

type DeleteRuleCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeleteRuleCmd) Name() string {
	return DeleteRuleCmdName
}

type DeleteRule struct {
	rules  RuleRepository
	tracer trace.Tracer
}

func (h *DeleteRule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "DeleteRule")
	defer span.End()
	co, ok := cmd.(DeleteRuleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteRuleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("rule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	r, err := findOwnRule(ctx, h.rules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = h.rules.Delete(ctx, r.ID()); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "rule deleted")
	return nil, nil
}

func NewDeleteRule(rules RuleRepository, tracer trace.Tracer) *DeleteRule {
	return &DeleteRule{rules: rules, tracer: tracer}
}
