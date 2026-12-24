package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListRulesQueryName = "list_rules"

type ListRulesQuery struct {
	OwnerID  uuid.UUID
	Locale   string
	TreeIDs  []uuid.UUID
	WorkKind string
	Month    time.Month
}

func (ListRulesQuery) Name() string {
	return ListRulesQueryName
}

func (q *ListRulesQuery) wants(d *rule.Details) bool {
	return (q.WorkKind == "" || d.Trigger.FollowsWork(work.Kind(q.WorkKind))) && (q.Month == 0 || d.Months.Includes(q.Month))
}

func (q *ListRulesQuery) needsTrees() bool {
	return len(q.TreeIDs) > 0 || q.WorkKind != "" || q.Month != 0
}

type ListRules struct {
	reader applicationReader
	rules  RuleRepository
	tracer trace.Tracer
}

func (l *ListRules) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListRules")
	defer span.End()
	q, ok := query.(ListRulesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListRulesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	found, err := l.rules.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	found = slices.DeleteFunc(slices.Clone(found), func(r *rule.Rule) bool {
		d := r.Details()
		return !q.wants(&d)
	})
	if len(found) == 0 {
		span.SetStatus(codes.Ok, "no rules")
		return []RuleView{}, nil
	}
	names, err := l.reader.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	scientific := names.scientificNames()
	views := make([]RuleView, 0, len(found))
	for _, r := range found {
		if v := names.ruleView(r, scientific, q.TreeIDs); len(v.Trees) > 0 || !q.needsTrees() {
			views = append(views, v)
		}
	}
	slices.SortStableFunc(views, func(a, b RuleView) int {
		if a.Trigger != b.Trigger {
			return slices.Index(rule.Triggers, rule.Trigger(a.Trigger)) - slices.Index(rule.Triggers, rule.Trigger(b.Trigger))
		}
		return names.collator.CompareString(a.Title, b.Title)
	})
	span.SetAttributes(attribute.Int("rules.count", len(views)))
	span.SetStatus(codes.Ok, "rules listed")
	return views, nil
}

func NewListRules(species SpeciesRepository, products ProductRepository, trees TreeRepository, rules RuleRepository, tracer trace.Tracer) *ListRules {
	return &ListRules{reader: applicationReader{species: species, products: products, trees: trees}, rules: rules, tracer: tracer}
}
