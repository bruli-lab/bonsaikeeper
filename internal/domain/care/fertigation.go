package care

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

const (
	Fertigation     product.Method = "fertigation"
	Bottle          product.Method = "bottle"
	MaxWaterLitres                 = 10000.0
	MaxBottleMl                    = 10000.0
	DefaultBottleMl                = 450.0
	MaxMixMl                       = 100000.0
	Millilitres     RateUnit       = "ml"
	Grams           RateUnit       = "g"
	tolerance                      = 1e-9
)

var (
	Methods       = []product.Method{product.Spray, product.Watering, Fertigation, Bottle, product.Granules, product.OtherMethod}
	ratePattern   = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?)\s*(ml|g)\s*/\s*l$`)
	amountPattern = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?)\s*(ml|g)$`)
)

type RateUnit string

type Rate struct {
	Amount float64
	Unit   RateUnit
}

func ParseRate(dose Dose) (Rate, error) {
	return parseQuantity(ratePattern, dose, ErrInvalidRate)
}

func ParseAmount(dose Dose) (Rate, error) {
	return parseQuantity(amountPattern, dose, ErrInvalidAmount)
}

func parseQuantity(pattern *regexp.Regexp, dose Dose, invalid error) (Rate, error) {
	match := pattern.FindStringSubmatch(strings.TrimSpace(dose.String()))
	if match == nil {
		return Rate{}, invalid
	}
	amount, err := strconv.ParseFloat(strings.Replace(match[1], ",", ".", 1), 64)
	if err != nil || amount <= 0 {
		return Rate{}, invalid
	}
	return Rate{Amount: amount, Unit: RateUnit(strings.ToLower(match[2]))}, nil
}

func UsesDosing(method product.Method) bool { return method == Fertigation || method == Bottle }

type Dosing struct {
	waterLitres float64
	mixMl       float64
}

func NewDosing(waterLitres, mixMl float64) (Dosing, error) {
	if !validQuantity(waterLitres, MaxWaterLitres) || !validQuantity(mixMl, MaxMixMl) {
		return Dosing{}, ErrInvalidDosing
	}
	return Dosing{waterLitres: waterLitres, mixMl: mixMl}, nil
}

func NewBottle(ml float64) (Dosing, error) {
	if !validQuantity(ml, MaxBottleMl) {
		return Dosing{}, ErrInvalidDosing
	}
	return Dosing{mixMl: ml}, nil
}

func DefaultDosing() Dosing { return Dosing{waterLitres: 10, mixMl: 60} }

func DefaultBottle() Dosing { return Dosing{mixMl: DefaultBottleMl} }

func (d Dosing) IsBottle() bool { return d.waterLitres == 0 && d.mixMl > 0 }

func (d Dosing) BottleMl() float64 {
	if !d.IsBottle() {
		return 0
	}
	return d.mixMl
}

func (d Dosing) fits(method product.Method) bool {
	switch method {
	case Fertigation:
		return d.waterLitres > 0
	case Bottle:
		return d.IsBottle()
	}
	return true
}

func validQuantity(value, upTo float64) bool {
	return !math.IsNaN(value) && value > 0 && value <= upTo
}

func (d Dosing) IsZero() bool { return d == Dosing{} }

func (d Dosing) WaterLitres() float64 { return d.waterLitres }

func (d Dosing) MixMl() float64 { return d.mixMl }

func (d Dosing) MaxRate() float64 {
	if d.waterLitres == 0 {
		return 0
	}
	return d.mixMl / d.waterLitres
}

type RecipeItem struct {
	ProductID uuid.UUID
	Rate      Rate
	Amount    float64
}

type Recipe struct {
	Dosing  Dosing
	Items   []RecipeItem
	WaterMl float64
}

type TooConcentratedError struct {
	Rate       float64
	MaxRate    float64
	Separately bool
}

func (e TooConcentratedError) Error() string {
	return "the products need more mix than the pump draws in one watering"
}

func (e TooConcentratedError) Is(target error) bool { return target == ErrTooConcentrated }

func (d Dosing) Recipe(products []ProductDose) (Recipe, error) {
	if d.IsZero() {
		return Recipe{}, ErrInvalidDosing
	}
	if d.IsBottle() {
		return d.bottleRecipe(products)
	}
	recipe := Recipe{Dosing: d, Items: make([]RecipeItem, 0, len(products))}
	var liquid, rate float64
	separately := true
	for _, p := range products {
		r, err := ParseRate(p.Dose)
		if err != nil {
			return Recipe{}, err
		}
		item := RecipeItem{ProductID: p.ProductID, Rate: r, Amount: r.Amount * d.waterLitres}
		if r.Unit == Millilitres {
			liquid += item.Amount
			rate += r.Amount
			separately = separately && item.Amount <= d.mixMl+tolerance
		}
		recipe.Items = append(recipe.Items, item)
	}
	if liquid > d.mixMl+tolerance {
		return Recipe{}, TooConcentratedError{Rate: rate, MaxRate: d.MaxRate(), Separately: separately && len(products) > 1}
	}
	recipe.WaterMl = math.Max(d.mixMl-liquid, 0)
	return recipe, nil
}

type BottleOverflowError struct {
	LiquidMl float64
	BottleMl float64
}

func (e BottleOverflowError) Error() string {
	return "the liquid products do not fit in the bottle"
}

func (e BottleOverflowError) Is(target error) bool { return target == ErrBottleOverflow }

func (d Dosing) bottleRecipe(products []ProductDose) (Recipe, error) {
	recipe := Recipe{Dosing: d, Items: make([]RecipeItem, 0, len(products))}
	var liquid float64
	for _, p := range products {
		r, err := ParseAmount(p.Dose)
		if err != nil {
			return Recipe{}, err
		}
		if r.Unit == Millilitres {
			liquid += r.Amount
		}
		recipe.Items = append(recipe.Items, RecipeItem{ProductID: p.ProductID, Rate: r, Amount: r.Amount})
	}
	if liquid > d.mixMl+tolerance {
		return Recipe{}, BottleOverflowError{LiquidMl: liquid, BottleMl: d.mixMl}
	}
	recipe.WaterMl = math.Max(d.mixMl-liquid, 0)
	return recipe, nil
}
