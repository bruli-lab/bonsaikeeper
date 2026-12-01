package care_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/stretchr/testify/require"
)

func TestParseDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "a valid date", value: " 2026-11-28 ", expected: "2026-11-28"},
		{name: "an empty value", value: "", expectedErr: care.ErrInvalidAppliedOn},
		{name: "an invalid date", value: "2026-02-30", expectedErr: care.ErrInvalidAppliedOn},
		{name: "another layout", value: "28/11/2026", expectedErr: care.ErrInvalidAppliedOn},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseDate function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			d, err := care.ParseDate(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, d.String())
		})
	}
}

func TestDate(t *testing.T) {
	t.Parallel()
	t.Run(`Given two dates,
	when they are compared,
	then the order is the calendar one`, func(t *testing.T) {
		t.Parallel()
		early := care.DateOf(time.Date(2026, time.November, 28, 23, 30, 0, 0, time.UTC))
		late, err := care.ParseDate("2026-11-29")
		require.NoError(t, err)

		require.True(t, late.After(early))
		require.True(t, early.Before(late))
		require.False(t, early.After(early))
		require.Equal(t, "2026-11-28", early.String())
		require.Equal(t, time.Date(2026, time.November, 28, 0, 0, 0, 0, time.UTC), early.Time())
		require.Empty(t, care.Date{}.String())
		require.True(t, care.Date{}.IsZero())
	})
}

func TestParseMethod(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value string
		expected    product.Method
		expectedErr error
	}{
		{name: "spray", value: "spray", expected: product.Spray},
		{name: "watering", value: "watering", expected: product.Watering},
		{name: "an empty value", value: "", expectedErr: care.ErrInvalidMethod},
		{name: "an unknown method", value: "injection", expectedErr: care.ErrInvalidMethod},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseMethod function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			m, err := care.ParseMethod(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, m)
		})
	}
}

func TestParseDose(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "a dose with extra spaces", value: "  3   ml/L ", expected: "3 ml/L"},
		{name: "no dose", value: "", expected: ""},
		{name: "a dose with the maximum length", value: strings.Repeat("a", care.MaxDoseLength), expected: strings.Repeat("a", care.MaxDoseLength)},
		{name: "a too long dose", value: strings.Repeat("a", care.MaxDoseLength+1), expectedErr: care.ErrInvalidDose},
		{name: "a dose with a control character", value: "3\x00ml", expectedErr: care.ErrInvalidDose},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseDose function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			d, err := care.ParseDose(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, d.String())
		})
	}
}

func TestParseNotes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "notes with several lines", value: " First line\r\nSecond\tline \n", expected: "First line\nSecond\tline"},
		{name: "no notes", value: "  ", expected: ""},
		{name: "too long notes", value: strings.Repeat("a", care.MaxNotesLength+1), expectedErr: care.ErrInvalidNotes},
		{name: "notes with a control character", value: "a\x07b", expectedErr: care.ErrInvalidNotes},
		{name: "invalid UTF-8", value: "a\xffb", expectedErr: care.ErrInvalidNotes},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseNotes function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			n, err := care.ParseNotes(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, n.String())
		})
	}
}
