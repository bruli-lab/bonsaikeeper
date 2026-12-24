package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateRuleCmdName = "update_rule"

type UpdateRuleCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   RuleInput
	At      time.Time
}

func (UpdateRuleCmd) Name() string {
	return UpdateRuleCmdName
}

type UpdateRule struct {
	products ProductRepository
	problems ProblemRepository
	rules    RuleRepository
	tracer   trace.Tracer
}

func (h *UpdateRule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "UpdateRule")
	defer span.End()
	co, ok := cmd.(UpdateRuleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateRuleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("rule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	r, err := findOwnRule(ctx, h.rules, co.ID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkRuleReferences(ctx, h.products, h.problems, co.OwnerID, &details); err != nil {
		return nil, recordError(span, err)
	}
	if err = r.Update(&details, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = h.rules.Update(ctx, r); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "rule updated")
	return nil, nil
}

func NewUpdateRule(products ProductRepository, problems ProblemRepository, rules RuleRepository, tracer trace.Tracer) *UpdateRule {
	return &UpdateRule{products: products, problems: problems, rules: rules, tracer: tracer}
}
