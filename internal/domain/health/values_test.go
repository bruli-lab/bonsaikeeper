package health_test

import (
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/stretchr/testify/require"
)

func TestParsers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		parse       func() error
		expectedErr error
	}{
		{name: "an unknown part", parse: func() error { _, err := health.ParseParts([]string{"fruit"}); return err }, expectedErr: health.ErrInvalidParts},
		{name: "a mask out of range", parse: func() error { _, err := health.PartsFromMask(64); return err }, expectedErr: health.ErrInvalidParts},
		{name: "a negative mask", parse: func() error { _, err := health.PartsFromMask(-1); return err }, expectedErr: health.ErrInvalidParts},
		{name: "an unknown result", parse: func() error { _, err := health.ParseResult(""); return err }, expectedErr: health.ErrInvalidResult},
		{name: "an unknown trend", parse: func() error { _, err := health.ParseTrend("ok"); return err }, expectedErr: health.ErrInvalidTrend},
		{name: "a wrong date", parse: func() error { _, err := health.ParseDate("02/12/2026"); return err }, expectedErr: health.ErrInvalidNoticedOn},
		{name: "an empty name", parse: func() error { _, err := health.ParseName("   "); return err }, expectedErr: health.ErrInvalidProblemName},
		{
			name: "a too long text",
			parse: func() error {
				_, err := health.ParseText(strings.Repeat("a", 2001), 2000, health.ErrInvalidNotes)
				return err
			},
			expectedErr: health.ErrInvalidNotes,
		},
		{
			name:        "a text with a control character",
			parse:       func() error { _, err := health.ParseText("a\x00b", 2000, health.ErrInvalidNotes); return err },
			expectedErr: health.ErrInvalidNotes,
		},
		{name: "a valid mask", parse: func() error { _, err := health.PartsFromMask(63); return err }},
		{name: "no trend", parse: func() error { _, err := health.ParseTrend(""); return err }},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is parsed,
		then it returns the expected error`, func(t *testing.T) {
			t.Parallel()

			err := tt.parse()

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
		})
	}

	t.Run(`Given parts,
	when they are parsed,
	then the mask keeps them in the catalogue order`, func(t *testing.T) {
		t.Parallel()

		parts, err := health.ParseParts([]string{"roots", "leaves", "roots"})

		require.NoError(t, err)
		require.Equal(t, []health.Part{health.Leaves, health.Roots}, parts.List())
		again, err := health.PartsFromMask(parts.Mask())
		require.NoError(t, err)
		require.Equal(t, parts, again)
	})

	t.Run(`Given two dates,
	when DaysUntil method is called,
	then it counts the days between them`, func(t *testing.T) {
		t.Parallel()

		require.Equal(t, 5, date("2026-11-28").DaysUntil(today))
		require.Equal(t, "2026-11-28", date("2026-11-28").String())
		require.Empty(t, health.Date{}.String())
	})
}
