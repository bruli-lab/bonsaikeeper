package care_test

import (
	"math"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestParseRate(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		dose        string
		expected    care.Rate
		expectedErr error
	}{
		"millilitres per litre":         {dose: "5 ml/L", expected: care.Rate{Amount: 5, Unit: care.Millilitres}},
		"a decimal comma and no spaces": {dose: "2,5ML/l", expected: care.Rate{Amount: 2.5, Unit: care.Millilitres}},
		"grams per litre":               {dose: "1.5 g / L", expected: care.Rate{Amount: 1.5, Unit: care.Grams}},
		"a range":                       {dose: "3–5 ml/L", expectedErr: care.ErrInvalidRate},
		"no unit":                       {dose: "5", expectedErr: care.ErrInvalidRate},
		"zero":                          {dose: "0 ml/L", expectedErr: care.ErrInvalidRate},
		"an empty dose":                 {dose: "", expectedErr: care.ErrInvalidRate},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when ParseRate is called,
		then it returns the expected rate`, func(t *testing.T) {
			t.Parallel()
			dose, err := care.ParseDose(tt.dose)
			require.NoError(t, err)

			rate, err := care.ParseRate(dose)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, rate)
		})
	}
}

func TestNewDosing(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		water, mix  float64
		expectedErr error
	}{
		"ten litres and sixty millilitres": {water: 10, mix: 60},
		"no water":                         {water: 0, mix: 60, expectedErr: care.ErrInvalidDosing},
		"a negative mix":                   {water: 10, mix: -1, expectedErr: care.ErrInvalidDosing},
		"too much water":                   {water: care.MaxWaterLitres + 1, mix: 60, expectedErr: care.ErrInvalidDosing},
		"not a number":                     {water: math.NaN(), mix: 60, expectedErr: care.ErrInvalidDosing},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when NewDosing is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			d, err := care.NewDosing(tt.water, tt.mix)

			require.ErrorIs(t, err, tt.expectedErr)
			if tt.expectedErr == nil {
				require.InDelta(t, tt.water, d.WaterLitres(), 1e-9)
				require.InDelta(t, tt.mix, d.MixMl(), 1e-9)
				require.InDelta(t, tt.mix/tt.water, d.MaxRate(), 1e-9)
			}
		})
	}
	require.Equal(t, must(care.NewDosing(10, 60)), care.DefaultDosing())
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestDosing_Recipe(t *testing.T) {
	t.Parallel()
	sulfatodyo, recobre, bioRend, salts := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tests := map[string]struct {
		dosing        care.Dosing
		products      []care.ProductDose
		expectedItems []float64
		expectedWater float64
		expectedErr   error
	}{
		"Re-cobre alone": {
			dosing: care.DefaultDosing(), products: []care.ProductDose{fixtures.ProductDose(recobre, "5 ml/L")},
			expectedItems: []float64{50}, expectedWater: 10,
		},
		"Sulfatodyo and Bio-Rend at the limit": {
			dosing:        care.DefaultDosing(),
			products:      []care.ProductDose{fixtures.ProductDose(sulfatodyo, "3 ml/L"), fixtures.ProductDose(bioRend, "3 ml/L")},
			expectedItems: []float64{30, 30}, expectedWater: 0,
		},
		"a powder dissolved in the water": {
			dosing:        care.DefaultDosing(),
			products:      []care.ProductDose{fixtures.ProductDose(bioRend, "3 ml/L"), fixtures.ProductDose(salts, "2 g/L")},
			expectedItems: []float64{30, 20}, expectedWater: 30,
		},
		"a dose that is not a single amount": {
			dosing: care.DefaultDosing(), products: []care.ProductDose{fixtures.ProductDose(bioRend, "3–5 ml/L")}, expectedErr: care.ErrInvalidRate,
		},
		"no dosing": {products: []care.ProductDose{fixtures.ProductDose(bioRend, "3 ml/L")}, expectedErr: care.ErrInvalidDosing},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when Recipe method is called,
		then it returns how much of each product and water to mix`, func(t *testing.T) {
			t.Parallel()

			recipe, err := tt.dosing.Recipe(tt.products)

			require.ErrorIs(t, err, tt.expectedErr)
			if tt.expectedErr != nil {
				return
			}
			amounts := make([]float64, 0, len(recipe.Items))
			for i, item := range recipe.Items {
				require.Equal(t, tt.products[i].ProductID, item.ProductID)
				amounts = append(amounts, item.Amount)
			}
			require.InDeltaSlice(t, tt.expectedItems, amounts, 1e-9)
			require.InDelta(t, tt.expectedWater, recipe.WaterMl, 1e-9)
			require.Equal(t, tt.dosing, recipe.Dosing)
		})
	}

	tooMuch := map[string]struct {
		products []care.ProductDose
		expected care.TooConcentratedError
	}{
		"strong Sulfatodyo alone": {
			products: []care.ProductDose{fixtures.ProductDose(sulfatodyo, "7 ml/L")},
			expected: care.TooConcentratedError{Rate: 7, MaxRate: 6},
		},
		"strong Sulfatodyo and Re-cobre": {
			products: []care.ProductDose{fixtures.ProductDose(sulfatodyo, "7 ml/L"), fixtures.ProductDose(recobre, "5 ml/L")},
			expected: care.TooConcentratedError{Rate: 12, MaxRate: 6},
		},
		"Sulfatodyo and Bio-Rend that fit one by one": {
			products: []care.ProductDose{fixtures.ProductDose(sulfatodyo, "3 ml/L"), fixtures.ProductDose(bioRend, "5 ml/L")},
			expected: care.TooConcentratedError{Rate: 8, MaxRate: 6, Separately: true},
		},
	}
	for name, tt := range tooMuch {
		t.Run(`Given `+name+` with ten litres and a sixty millilitre pump,
		when Recipe method is called,
		then it says that the mix does not fit in the pump`, func(t *testing.T) {
			t.Parallel()

			_, err := care.DefaultDosing().Recipe(tt.products)

			require.ErrorIs(t, err, care.ErrTooConcentrated)
			var tooConcentrated care.TooConcentratedError
			require.ErrorAs(t, err, &tooConcentrated)
			require.InDelta(t, tt.expected.Rate, tooConcentrated.Rate, 1e-9)
			require.InDelta(t, tt.expected.MaxRate, tooConcentrated.MaxRate, 1e-9)
			require.Equal(t, tt.expected.Separately, tooConcentrated.Separately)
			require.NotEmpty(t, tooConcentrated.Error())
		})
	}
}

func TestDetails_Fertigation(t *testing.T) {
	t.Parallel()
	bioRend := uuid.New()
	fertigation := func(dosing care.Dosing, dose string) care.Details {
		d := fixtures.ApplicationBuilder{
			Method: new(care.Fertigation), Products: new([]care.ProductDose{fixtures.ProductDose(bioRend, dose)}),
		}.Details()
		d.Dosing = dosing
		return d
	}
	t.Run(`Given an automated watering with its dosing,
	when New function is called,
	then the application keeps the dosing and gives its recipe`, func(t *testing.T) {
		t.Parallel()
		details := fertigation(care.DefaultDosing(), "3 ml/L")

		a, err := care.New(uuid.New(), uuid.New(), &details, []uuid.UUID{juniper}, []uuid.UUID{firstID}, now)

		require.NoError(t, err)
		saved := a.Details()
		require.Equal(t, care.DefaultDosing(), saved.Dosing)
		recipe, ok := saved.Recipe()
		require.True(t, ok)
		require.InDelta(t, 30.0, recipe.WaterMl, 1e-9)
	})

	t.Run(`Given a spray with a dosing,
	when New function is called,
	then the dosing is dropped and there is no recipe`, func(t *testing.T) {
		t.Parallel()
		details := fertigation(care.DefaultDosing(), "3 ml/L")
		details.Method = product.Spray

		a, err := care.New(uuid.New(), uuid.New(), &details, []uuid.UUID{juniper}, []uuid.UUID{firstID}, now)

		require.NoError(t, err)
		saved := a.Details()
		require.True(t, saved.Dosing.IsZero())
		_, ok := saved.Recipe()
		require.False(t, ok)
	})

	invalid := map[string]struct {
		details     care.Details
		expectedErr error
	}{
		"no dosing":         {details: fertigation(care.Dosing{}, "3 ml/L"), expectedErr: care.ErrInvalidDosing},
		"a range as a dose": {details: fertigation(care.DefaultDosing(), "3–5 ml/L"), expectedErr: care.ErrInvalidRate},
		"too much product":  {details: fertigation(care.DefaultDosing(), "7 ml/L"), expectedErr: care.ErrTooConcentrated},
	}
	for name, tt := range invalid {
		t.Run(`Given an automated watering with `+name+`,
		when New function and NewSchedule are called,
		then they return an error`, func(t *testing.T) {
			t.Parallel()

			_, err := care.New(uuid.New(), uuid.New(), &tt.details, []uuid.UUID{juniper}, []uuid.UUID{firstID}, now)
			require.ErrorIs(t, err, tt.expectedErr)

			plan := care.Plan{Products: tt.details.Products, Method: tt.details.Method, Dosing: tt.details.Dosing}
			_, err = care.NewSchedule(uuid.New(), uuid.New(), &plan, []uuid.UUID{juniper}, fixtures.MustRepeat("week", 1), care.DateOf(now), now)
			require.ErrorIs(t, err, tt.expectedErr)
		})
	}

	t.Run(`Given a schedule of an automated watering,
	when Details method is called,
	then the application gets the dosing of the plan`, func(t *testing.T) {
		t.Parallel()
		dosing := must(care.NewDosing(8, 40))
		plan := care.Plan{Products: []care.ProductDose{fixtures.ProductDose(bioRend, "4 ml/L")}, Method: care.Fertigation, Dosing: dosing}
		s, err := care.NewSchedule(uuid.New(), uuid.New(), &plan, []uuid.UUID{juniper}, fixtures.MustRepeat("week", 1), care.DateOf(now), now)
		require.NoError(t, err)

		saved := s.Plan()
		recipe, ok := saved.Recipe()

		require.True(t, ok)
		require.InDelta(t, 8.0, recipe.WaterMl, 1e-9)
		require.Equal(t, dosing, s.Details(care.DateOf(now)).Dosing)
	})
}
