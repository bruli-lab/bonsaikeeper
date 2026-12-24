package rule

import (
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
)

type Trigger string

const (
	Pruning       Trigger = "pruning"
	Pinching      Trigger = "pinching"
	CandleRemoval Trigger = "candle_removal"
	Defoliation   Trigger = "defoliation"
	Transplant    Trigger = "transplant"
	Deadwood      Trigger = "deadwood"
	Hail          Trigger = "hail"
	Rain          Trigger = "rain"
	Heat          Trigger = "heat"
	Storm         Trigger = "storm"
	Disease       Trigger = "disease"
	Other         Trigger = "other"
)

var Triggers = []Trigger{Pruning, Pinching, CandleRemoval, Defoliation, Transplant, Deadwood, Hail, Rain, Heat, Storm, Disease, Other}

var workKinds = map[Trigger][]work.Kind{
	Pruning:       {work.StructuralPruning, work.MaintenancePruning},
	Pinching:      {work.Pinching},
	CandleRemoval: {work.CandleRemoval},
	Defoliation:   {work.Defoliation},
	Transplant:    {work.Transplant},
	Deadwood:      {work.Deadwood},
}

func ParseTrigger(value string) (Trigger, error) {
	t := Trigger(value)
	if !slices.Contains(Triggers, t) {
		return "", ErrInvalidTrigger
	}
	return t, nil
}

func (t Trigger) String() string { return string(t) }

func (t Trigger) FollowsWork(kind work.Kind) bool { return slices.Contains(workKinds[t], kind) }
