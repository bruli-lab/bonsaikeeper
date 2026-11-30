package species_test

import (
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/stretchr/testify/require"
)

func TestParseTexts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		parse                 func(string) (string, error)
		expectedErr           error
	}{
		{name: "a scientific name with extra spaces", parse: scientificName, value: "  Pinus   thunbergii 'Kotobuki' ", expected: "Pinus thunbergii 'Kotobuki'"},
		{name: "a scientific name of 120 characters", parse: scientificName, value: strings.Repeat("x", 120), expected: strings.Repeat("x", 120)},
		{name: "a scientific name of 121 characters", parse: scientificName, value: strings.Repeat("x", 121), expectedErr: species.ErrInvalidScientificName},
		{name: "a blank scientific name", parse: scientificName, value: "  ", expectedErr: species.ErrInvalidScientificName},
		{name: "a name", parse: name, value: "Auró japonès", expected: "Auró japonès"},
		{name: "a name of 81 characters", parse: name, value: strings.Repeat("à", 81), expectedErr: species.ErrInvalidName},
		{name: "a name with a control character", parse: name, value: "Om\x00", expectedErr: species.ErrInvalidName},
		{name: "a name with invalid UTF-8", parse: name, value: "Om\xff", expectedErr: species.ErrInvalidName},
		{name: "a family", parse: family, value: "Pinaceae", expected: "Pinaceae"},
		{name: "an empty family", parse: family, value: "", expectedErr: species.ErrInvalidFamily},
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

func scientificName(value string) (string, error) {
	parsed, err := species.ParseScientificName(value)
	return parsed.String(), err
}

func name(value string) (string, error) {
	parsed, err := species.ParseName(value)
	return parsed.String(), err
}

func family(value string) (string, error) {
	parsed, err := species.ParseFamily(value)
	return parsed.String(), err
}

func TestParseKinds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		parse                 func(string) (string, error)
		expectedErr           error
	}{
		{name: "the conifer group", parse: group, value: "conifer", expected: "conifer"},
		{name: "the broadleaf group", parse: group, value: "broadleaf", expected: "broadleaf"},
		{name: "the tropical group", parse: group, value: "tropical", expected: "tropical"},
		{name: "an unknown group", parse: group, value: "shrub", expectedErr: species.ErrInvalidGroup},
		{name: "deciduous foliage", parse: foliage, value: "deciduous", expected: "deciduous"},
		{name: "evergreen foliage", parse: foliage, value: "evergreen", expected: "evergreen"},
		{name: "semi-evergreen foliage", parse: foliage, value: "semi_evergreen", expected: "semi_evergreen"},
		{name: "an unknown foliage", parse: foliage, value: "", expectedErr: species.ErrInvalidFoliage},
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

func group(value string) (string, error) {
	parsed, err := species.ParseGroup(value)
	return parsed.String(), err
}

func foliage(value string) (string, error) {
	parsed, err := species.ParseFoliage(value)
	return parsed.String(), err
}
