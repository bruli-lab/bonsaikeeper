package care_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestParseAmount(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		dose        string
		expected    care.Rate
		expectedErr error
	}{
		"millilitres":                   {dose: "8 ml", expected: care.Rate{Amount: 8, Unit: care.Millilitres}},
		"grams with a decimal comma":    {dose: "5,4g", expected: care.Rate{Amount: 5.4, Unit: care.Grams}},
		"a dose per litre":              {dose: "8 ml/L", expectedErr: care.ErrInvalidAmount},
		"no unit":                       {dose: "8", expectedErr: care.ErrInvalidAmount},
		"zero":                          {dose: "0 ml", expectedErr: care.ErrInvalidAmount},
		"an empty dose":                 {dose: "", expectedErr: care.ErrInvalidAmount},
		"millilitres in capital letter": {dose: "32 ML", expected: care.Rate{Amount: 32, Unit: care.Millilitres}},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when ParseAmount is called,
		then it returns the expected amount`, func(t *testing.T) {
			t.Parallel()

			amount, err := care.ParseAmount(must(care.ParseDose(tt.dose)))

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, amount)
		})
	}
}

func TestBottleRecipe(t *testing.T) {
	t.Parallel()
	fertiliser, phosphite, epsom := uuid.New(), uuid.New(), uuid.New()
	tests := map[string]struct {
		bottle      float64
		products    []care.ProductDose
		expectedErr error
		water       float64
	}{
		"fertiliser, phosphite and Epsom salt": {
			bottle:   450,
			products: []care.ProductDose{fixtures.ProductDose(fertiliser, "8 ml"), fixtures.ProductDose(phosphite, "32 ml"), fixtures.ProductDose(epsom, "5,4 g")},
			water:    410,
		},
		"only grams":           {bottle: 450, products: []care.ProductDose{fixtures.ProductDose(epsom, "5,4 g")}, water: 450},
		"the bottle just full": {bottle: 40, products: []care.ProductDose{fixtures.ProductDose(fertiliser, "8 ml"), fixtures.ProductDose(phosphite, "32 ml")}},
		"more than the bottle": {bottle: 30, products: []care.ProductDose{fixtures.ProductDose(phosphite, "32 ml")}, expectedErr: care.ErrBottleOverflow},
		"a dose per litre":     {bottle: 450, products: []care.ProductDose{fixtures.ProductDose(phosphite, "3 ml/L")}, expectedErr: care.ErrInvalidAmount},
		"an invalid bottle":    {bottle: 0, expectedErr: care.ErrInvalidDosing},
		"a bottle too big":     {bottle: care.MaxBottleMl + 1, expectedErr: care.ErrInvalidDosing},
	}
	for name, tt := range tests {
		t.Run(`Given a bottle and `+name+`,
		when the recipe is computed,
		then the water fills the bottle up and the grams do not take any room`, func(t *testing.T) {
			t.Parallel()
			bottle, err := care.NewBottle(tt.bottle)
			if err != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}

			recipe, err := bottle.Recipe(tt.products)

			require.ErrorIs(t, err, tt.expectedErr)
			if tt.expectedErr != nil {
				return
			}
			require.True(t, bottle.IsBottle())
			require.InDelta(t, tt.bottle, bottle.BottleMl(), 1e-9)
			require.InDelta(t, tt.water, recipe.WaterMl, 1e-9)
			require.Len(t, recipe.Items, len(tt.products))
		})
	}
}

func TestApplication_Bottle(t *testing.T) {
	t.Parallel()
	productID := uuid.New()
	tests := map[string]struct {
		dosing      care.Dosing
		dose        string
		expectedErr error
	}{
		"a bottle and an amount":       {dosing: care.DefaultBottle(), dose: "8 ml"},
		"the pump dosing instead":      {dosing: care.DefaultDosing(), dose: "8 ml", expectedErr: care.ErrInvalidDosing},
		"no dosing":                    {dose: "8 ml", expectedErr: care.ErrInvalidDosing},
		"a dose per litre in a bottle": {dosing: care.DefaultBottle(), dose: "8 ml/L", expectedErr: care.ErrInvalidAmount},
		"more liquid than the bottle":  {dosing: care.DefaultBottle(), dose: "451 ml", expectedErr: care.ErrBottleOverflow},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when a weekly bottle application is created,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			details := fixtures.ApplicationBuilder{}.Details()
			details.Method, details.Dosing, details.Products = care.Bottle, tt.dosing, []care.ProductDose{fixtures.ProductDose(productID, tt.dose)}

			a, err := care.New(uuid.New(), uuid.New(), &details, []uuid.UUID{uuid.New()}, []uuid.UUID{uuid.New()}, fixtures.CreatedAt)

			require.ErrorIs(t, err, tt.expectedErr)
			if tt.expectedErr == nil {
				d := a.Details()
				recipe, ok := d.Recipe()
				require.True(t, ok)
				require.InDelta(t, 442, recipe.WaterMl, 1e-9)
			}
		})
	}
}
