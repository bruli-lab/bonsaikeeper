package product_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/stretchr/testify/require"
)

func TestParseRotation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expected    product.Rotation
		expectedErr error
	}{
		{name: "no rotation", expected: product.NoRotation},
		{name: "copper", value: "copper", expected: product.Copper},
		{name: "sulphur", value: "sulphur", expected: product.Sulphur},
		{name: "an oil", value: "oil", expected: product.Oil},
		{name: "an unknown rotation", value: "iron", expectedErr: product.ErrInvalidRotation},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is parsed,
		then it returns the rotation or the error`, func(t *testing.T) {
			t.Parallel()

			got, err := product.ParseRotation(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, got)
		})
	}
}

func TestParseYearlyLimit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		value        string
		expected     int
		expectedText string
		expectedErr  error
	}{
		{name: "no limit", value: " "},
		{name: "four a year", value: " 4 ", expected: 4, expectedText: "4"},
		{name: "once a week", value: "52", expected: 52, expectedText: "52"},
		{name: "zero", value: "0", expectedErr: product.ErrInvalidYearlyLimit},
		{name: "a negative limit", value: "-1", expectedErr: product.ErrInvalidYearlyLimit},
		{name: "too many", value: "53", expectedErr: product.ErrInvalidYearlyLimit},
		{name: "a text", value: "four", expectedErr: product.ErrInvalidYearlyLimit},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is parsed,
		then it returns the limit or the error`, func(t *testing.T) {
			t.Parallel()

			got, err := product.ParseYearlyLimit(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, got.Int())
			require.Equal(t, tt.expectedText, got.String())
		})
	}
}
