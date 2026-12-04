package app

import (
	"context"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
)

type WorkTemplateView struct {
	ID          uuid.UUID
	Name        string
	Kind        string
	Description string
	FromMonth   int
	FromDay     int
	ToMonth     int
	ToDay       int
	Suggested   string
	PlanID      uuid.UUID
	PlannedOn   string
	Done        bool
	JoinOn      string
	Declined    bool
}

func workTemplateViewOf(t *work.Template, locale string, today care.Date) WorkTemplateView {
	d := t.Data()
	name, description := d.NameCa, d.DescriptionCa
	if locale == "en" {
		name, description = d.NameEn, d.DescriptionEn
	}
	return WorkTemplateView{
		ID: d.ID, Name: name, Kind: d.Kind.String(), Description: description,
		FromMonth: int(d.From.Month), FromDay: d.From.Day, ToMonth: int(d.To.Month), ToDay: d.To.Day,
		Suggested: suggested(t, today),
	}
}

func suggested(t *work.Template, today care.Date) string {
	if today.IsZero() {
		return ""
	}
	return t.SuggestedDate(today).String()
}

func findTemplate(ctx context.Context, templates WorkTemplateRepository, id uuid.UUID) (*work.Template, error) {
	all, err := templates.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range all {
		if t.ID() == id {
			return t, nil
		}
	}
	return nil, work.ErrTemplateNotFound
}

func templatePlan(planned []*work.Planned, templateID uuid.UUID) *work.Planned {
	for _, p := range planned {
		if p.TemplateID() == templateID {
			return p
		}
	}
	return nil
}
