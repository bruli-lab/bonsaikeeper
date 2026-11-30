package product_test

import (
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/stretchr/testify/require"
)

func TestParseTexts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		parse                 func(string) (string, error)
		expectedErr           error
	}{
		{name: "a name with extra spaces", parse: name, value: "  Re-cobre   ", expected: "Re-cobre"},
		{name: "a blank name", parse: name, value: " ", expectedErr: product.ErrInvalidName},
		{name: "a name of 81 characters", parse: name, value: strings.Repeat("x", 81), expectedErr: product.ErrInvalidName},
		{name: "an empty brand", parse: brand, value: "", expected: ""},
		{name: "a brand with a line break", parse: brand, value: "Com\npo", expected: "Com po"},
		{name: "a brand with a control character", parse: brand, value: "Com\x00po", expectedErr: product.ErrInvalidBrand},
		{name: "a dose", parse: dose, value: "3–5 ml/L", expected: "3–5 ml/L"},
		{name: "a too long dose", parse: dose, value: strings.Repeat("x", 81), expectedErr: product.ErrInvalidDose},
		{name: "a composition with several lines", parse: composition, value: "Cobre 70 g/L\r\nSofre 20 g/L ", expected: "Cobre 70 g/L\nSofre 20 g/L"},
		{name: "a too long composition", parse: composition, value: strings.Repeat("x", 501), expectedErr: product.ErrInvalidComposition},
		{name: "a description of 2000 characters", parse: description, value: strings.Repeat("é", 2000), expected: strings.Repeat("é", 2000)},
		{name: "a description with a control character", parse: description, value: "Bo\x00", expectedErr: product.ErrInvalidDescription},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is parsed,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			parsed, err := tt.parse(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, parsed)
		})
	}
}

func name(value string) (string, error) {
	parsed, err := product.ParseName(value)
	return parsed.String(), err
}

func brand(value string) (string, error) {
	parsed, err := product.ParseBrand(value)
	return parsed.String(), err
}

func dose(value string) (string, error) {
	parsed, err := product.ParseDose(value)
	return parsed.String(), err
}

func composition(value string) (string, error) {
	parsed, err := product.ParseComposition(value)
	return parsed.String(), err
}

func description(value string) (string, error) {
	parsed, err := product.ParseDescription(value)
	return parsed.String(), err
}

func TestParseType(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"fungicide", "insecticide", "acaricide", "fertilizer", "biostimulant", "other"} {
		t.Run(`Given the type `+value+`,
		when ParseType function is called,
		then it is accepted`, func(t *testing.T) {
			t.Parallel()

			parsed, err := product.ParseType(value)

			require.NoError(t, err)
			require.Equal(t, value, parsed.String())
		})
	}

	t.Run(`Given an unknown type,
	when ParseType function is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()

		_, err := product.ParseType("herbicide")

		require.ErrorIs(t, err, product.ErrInvalidType)
	})
}

func TestParseMethods(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		values      []string
		expected    []product.Method
		expectedErr error
	}{
		{name: "one method", values: []string{"watering"}, expected: []product.Method{product.Watering}},
		{name: "repeated methods out of order", values: []string{"other", "spray", "other"}, expected: []product.Method{product.Spray, product.OtherMethod}},
		{name: "no methods", values: nil, expectedErr: product.ErrInvalidMethods},
		{name: "an unknown method", values: []string{"spray", "injection"}, expectedErr: product.ErrInvalidMethods},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseMethods function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			methods, err := product.ParseMethods(tt.values)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, methods)
		})
	}
}
