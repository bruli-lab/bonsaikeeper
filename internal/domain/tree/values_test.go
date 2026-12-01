package tree_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/stretchr/testify/require"
)

func TestParseName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "a name with extra spaces", value: "  Om   del   pati ", expected: "Om del pati"},
		{name: "a name of 80 characters", value: strings.Repeat("à", 80), expected: strings.Repeat("à", 80)},
		{name: "an empty name", value: "   ", expectedErr: tree.ErrInvalidName},
		{name: "a name of 81 characters", value: strings.Repeat("a", 81), expectedErr: tree.ErrInvalidName},
		{name: "a name with a control character", value: "Om\x00", expectedErr: tree.ErrInvalidName},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseName function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			n, err := tree.ParseName(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, n.String())
		})
	}
}

func TestParseNotes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "multiline notes", value: " Wired in 2025.\r\nRepot in spring. ", expected: "Wired in 2025.\nRepot in spring."},
		{name: "empty notes", value: "", expected: ""},
		{name: "notes of 2001 characters", value: strings.Repeat("a", 2001), expectedErr: tree.ErrInvalidNotes},
		{name: "notes with a control character", value: "a\x07b", expectedErr: tree.ErrInvalidNotes},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseNotes function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			n, err := tree.ParseNotes(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, n.String())
		})
	}
}

func TestParseDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedZero          bool
		expectedErr           error
	}{
		{name: "a date", value: " 2024-03-15 ", expected: "2024-03-15"},
		{name: "no date", value: "", expected: "", expectedZero: true},
		{name: "a date in another format", value: "15/03/2024", expectedZero: true, expectedErr: tree.ErrInvalidAcquiredOn},
		{name: "an impossible date", value: "2024-02-30", expectedZero: true, expectedErr: tree.ErrInvalidAcquiredOn},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseDate function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			d, err := tree.ParseDate(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, d.String())
			require.Equal(t, tt.expectedZero, d.IsZero())
		})
	}

	t.Run(`Given a time late at night in Madrid,
	when DateOf function is called,
	then it returns the local day`, func(t *testing.T) {
		t.Parallel()
		madrid, err := time.LoadLocation("Europe/Madrid")
		require.NoError(t, err)

		d := tree.DateOf(time.Date(2026, time.November, 30, 23, 30, 0, 0, time.UTC).In(madrid))

		require.Equal(t, "2026-12-01", d.String())
		require.Equal(t, time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC), d.Time())
	})
}

func TestParseKinds(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", "nursery", "hobbyist", "online", "yamadori", "cutting", "seed", "gift", "other"} {
		t.Run(`Given the source "`+s+`",
		when ParseSource function is called,
		then it is accepted`, func(t *testing.T) {
			t.Parallel()

			source, err := tree.ParseSource(s)

			require.NoError(t, err)
			require.Equal(t, s, source.String())
		})
	}
	for _, s := range []string{"active", "sold", "given_away", "dead"} {
		t.Run(`Given the status "`+s+`",
		when ParseStatus function is called,
		then it is accepted`, func(t *testing.T) {
			t.Parallel()

			status, err := tree.ParseStatus(s)

			require.NoError(t, err)
			require.Equal(t, s, status.String())
		})
	}
	t.Run(`Given unknown values,
	when they are parsed,
	then it returns the errors`, func(t *testing.T) {
		t.Parallel()

		_, sourceErr := tree.ParseSource("market")
		_, statusErr := tree.ParseStatus("")

		require.ErrorIs(t, sourceErr, tree.ErrInvalidSource)
		require.ErrorIs(t, statusErr, tree.ErrInvalidStatus)
	})
}
