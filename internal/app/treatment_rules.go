package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type treatmentRules struct {
	names  *applicationNames
	all    []care.Treatment
	labels map[uuid.UUID]string
	today  care.Date
}

func loadTreatments(
	ctx context.Context, schedules ScheduleRepository, applications ApplicationRepository, names *applicationNames, ownerID uuid.UUID, today, from care.Date,
) (*treatmentRules, []*care.Schedule, error) {
	planned, err := schedules.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, nil, err
	}
	applied, err := applications.FindByOwner(ctx, ownerID, &ApplicationFilter{From: from})
	if err != nil {
		return nil, nil, err
	}
	t := &treatmentRules{
		names: names, today: today, all: make([]care.Treatment, 0, len(planned)+len(applied)+1), labels: make(map[uuid.UUID]string, len(planned)+len(applied)),
	}
	for _, a := range applied {
		t.all = append(t.all, care.AppliedTreatment(a))
		t.labels[a.ID()] = names.productViews(a.Details().Products).Names()
	}
	for _, s := range planned {
		treeIDs, _ := targetTrees(names.all, s)
		t.all = append(t.all, care.ScheduledTreatment(s, treeIDs, today, endOfNextYear(today)))
		t.labels[s.ID()] = names.productViews(s.Plan().Products).Names()
	}
	return t, planned, nil
}

func (t *treatmentRules) clashes(step *care.Treatment) []ClashView {
	rotations, _ := productRules(t.names.products)
	found := care.FindClashes(step, t.all, rotations, t.today)
	views := make([]ClashView, 0, len(found))
	for i := range found {
		clash := &found[i]
		views = append(views, ClashView{
			StepID: step.ID, On: clash.On.String(), Rotation: clash.Rotation.String(), OtherID: clash.OtherID, Application: clash.Application,
			Mixed: clash.OtherID == step.ID, OtherOn: clash.OtherOn.String(), OtherRotation: clash.OtherRotation.String(),
			OtherProducts: t.labels[clash.OtherID], Trees: t.names.refs(clash.TreeIDs, t.names.trees), MarginDays: clash.MarginDays,
		})
	}
	return views
}

func (t *treatmentRules) years(treeIDs, only []uuid.UUID) []YearCountView {
	_, limits := productRules(t.names.products)
	var views []YearCountView
	for _, count := range care.CountYears(treeIDs, t.all, limits, t.today) {
		if only != nil && !slices.Contains(only, count.ProductID) {
			continue
		}
		views = append(views, YearCountView{
			Tree:    NamedRef{ID: count.TreeID, Name: t.names.trees[count.TreeID]},
			Product: NamedRef{ID: count.ProductID, Name: t.names.products[count.ProductID].Details().Name.String()},
			Year:    count.Year, Done: count.Done, Planned: count.Planned, Limit: count.Limit, Over: count.Over(),
		})
	}
	return views
}
