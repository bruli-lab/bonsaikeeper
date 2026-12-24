package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateRuleCmdName = "create_rule"

type CreateRuleCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Input   RuleInput
	At      time.Time
}

func (CreateRuleCmd) Name() string {
	return CreateRuleCmdName
}

type CreateRule struct {
	products ProductRepository
	problems ProblemRepository
	rules    RuleRepository
	tracer   trace.Tracer
}

func (h *CreateRule) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "CreateRule")
	defer span.End()
	co, ok := cmd.(CreateRuleCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateRuleCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("rule.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = checkRuleReferences(ctx, h.products, h.problems, co.OwnerID, &details); err != nil {
		return nil, recordError(span, err)
	}
	r, err := rule.New(co.ID, co.OwnerID, &details, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = h.rules.Add(ctx, r); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "rule created")
	return nil, nil
}

func NewCreateRule(products ProductRepository, problems ProblemRepository, rules RuleRepository, tracer trace.Tracer) *CreateRule {
	return &CreateRule{products: products, problems: problems, rules: rules, tracer: tracer}
}
