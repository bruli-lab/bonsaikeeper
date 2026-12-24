package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindRuleQueryName = "find_rule"

type FindRuleQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Locale  string
}

func (FindRuleQuery) Name() string {
	return FindRuleQueryName
}

type FindRule struct {
	reader ruleReader
	rules  RuleRepository
	tracer trace.Tracer
}

func (f *FindRule) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindRule")
	defer span.End()
	q, ok := query.(FindRuleQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindRuleQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("rule.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	r, err := findOwnRule(ctx, f.rules, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := f.reader.load(ctx, q.OwnerID, q.Locale, r)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "rule found")
	return names.ruleView(r, nil), nil
}

func NewFindRule(
	species SpeciesRepository, products ProductRepository, trees TreeRepository, problems ProblemRepository, rules RuleRepository, tracer trace.Tracer,
) *FindRule {
	return &FindRule{reader: ruleReader{names: applicationReader{species: species, products: products, trees: trees}, problems: problems}, rules: rules, tracer: tracer}
}
