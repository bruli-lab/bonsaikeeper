package work

import "slices"

type Kind string

const (
	StructuralPruning  Kind = "structural_pruning"
	MaintenancePruning Kind = "maintenance_pruning"
	Pinching           Kind = "pinching"
	CandleRemoval      Kind = "candle_removal"
	Defoliation        Kind = "defoliation"
	WiringOn           Kind = "wiring_on"
	WiringOff          Kind = "wiring_off"
	Transplant         Kind = "transplant"
	Deadwood           Kind = "deadwood"
	Layering           Kind = "layering"
	Inspection         Kind = "inspection"
	Other              Kind = "other"
)

var Kinds = []Kind{StructuralPruning, MaintenancePruning, Pinching, CandleRemoval, Defoliation, WiringOn, WiringOff, Transplant, Deadwood, Layering, Inspection, Other}

func ParseKind(value string) (Kind, error) {
	k := Kind(value)
	if !slices.Contains(Kinds, k) {
		return "", ErrInvalidKind
	}
	return k, nil
}

func (k Kind) String() string { return string(k) }
