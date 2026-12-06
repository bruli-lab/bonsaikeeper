package app

import (
	"strconv"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
)

type DosingInput struct {
	WaterLitres string
	MixMl       string
	BottleMl    string
}

func (in DosingInput) dosing() (care.Dosing, error) {
	water, err := parseQuantity(in.WaterLitres)
	if err != nil {
		return care.Dosing{}, err
	}
	mix, err := parseQuantity(in.MixMl)
	if err != nil {
		return care.Dosing{}, err
	}
	return care.NewDosing(water, mix)
}

func (in DosingInput) forMethod(method product.Method) (care.Dosing, error) {
	switch method {
	case care.Fertigation:
		return in.dosing()
	case care.Bottle:
		ml, err := parseQuantity(in.BottleMl)
		if err != nil {
			return care.Dosing{}, err
		}
		return care.NewBottle(ml)
	}
	return care.Dosing{}, nil
}

func parseQuantity(value string) (float64, error) {
	parsed, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(value), ",", ".", 1), 64)
	if err != nil {
		return 0, care.ErrInvalidDosing
	}
	return parsed, nil
}

type RecipeItemView struct {
	Name   string
	Amount float64
	Unit   string
}

type RecipeView struct {
	BottleMl    float64
	WaterLitres float64
	MixMl       float64
	MaxRate     float64
	Items       []RecipeItemView
	WaterMl     float64
}

func (n *applicationNames) recipeView(recipe *care.Recipe, ok bool) *RecipeView {
	if !ok {
		return nil
	}
	v := &RecipeView{
		BottleMl: recipe.Dosing.BottleMl(), WaterLitres: recipe.Dosing.WaterLitres(), MixMl: recipe.Dosing.MixMl(), MaxRate: recipe.Dosing.MaxRate(), WaterMl: recipe.WaterMl,
		Items: make([]RecipeItemView, 0, len(recipe.Items)),
	}
	for _, item := range recipe.Items {
		name := ""
		if p, found := n.products[item.ProductID]; found {
			name = p.Details().Name.String()
		}
		v.Items = append(v.Items, RecipeItemView{Name: name, Amount: item.Amount, Unit: string(item.Rate.Unit)})
	}
	return v
}
