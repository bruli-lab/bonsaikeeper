package photo_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/stretchr/testify/require"
)

func TestParseFormat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		value               string
		expectedErr         error
		expectedContentType string
	}{
		{name: "jpeg", value: "jpeg", expectedContentType: "image/jpeg"},
		{name: "png", value: "png", expectedContentType: "image/png"},
		{name: "webp", value: "webp", expectedContentType: "image/webp"},
		{name: "heic", value: "heic", expectedErr: photo.ErrUnsupportedFormat},
	}
	for _, tt := range tests {
		t.Run(`Given the format `+tt.name+`,
		when ParseFormat is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			format, err := photo.ParseFormat(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedContentType, format.ContentType())
			require.Equal(t, tt.value, format.String())
		})
	}
}

func TestParseSize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expectedErr error
	}{
		{name: "a thumbnail", value: "thumb"},
		{name: "a medium size", value: "medium"},
		{name: "the original", value: "original"},
		{name: "an unknown size", value: "large", expectedErr: photo.ErrInvalidSize},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseSize is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			size, err := photo.ParseSize(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.value, size.String())
		})
	}
}

func TestParseCaption(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expected    string
		expectedErr error
	}{
		{name: "an empty caption", value: "  ", expected: ""},
		{name: "spaces to collapse", value: "  First   wiring \n", expected: "First wiring"},
		{name: "a caption at the limit", value: strings.Repeat("à", photo.MaxCaptionLength), expected: strings.Repeat("à", photo.MaxCaptionLength)},
		{name: "a long caption", value: strings.Repeat("a", photo.MaxCaptionLength+1), expectedErr: photo.ErrInvalidCaption},
		{name: "a control character", value: "bad\x00caption", expectedErr: photo.ErrInvalidCaption},
		{name: "invalid UTF-8", value: "\xff", expectedErr: photo.ErrInvalidCaption},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseCaption is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			caption, err := photo.ParseCaption(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, caption.String())
		})
	}
}

func TestParseDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       string
		expected    string
		expectedErr error
	}{
		{name: "a valid date", value: " 2025-04-02 ", expected: "2025-04-02"},
		{name: "an empty date", value: "", expectedErr: photo.ErrInvalidTakenOn},
		{name: "a wrong date", value: "2025-02-30", expectedErr: photo.ErrInvalidTakenOn},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseDate is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			date, err := photo.ParseDate(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, date.String())
			require.Equal(t, date, photo.DateOf(date.Time().Add(23*time.Hour)))
		})
	}
}

func TestFile_Fit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		file           photo.File
		edge           int
		expectedWidth  int
		expectedHeight int
	}{
		{name: "a landscape photo", file: photo.File{Width: 4000, Height: 3000}, edge: 1600, expectedWidth: 1600, expectedHeight: 1200},
		{name: "a portrait photo", file: photo.File{Width: 3000, Height: 4000}, edge: 480, expectedWidth: 360, expectedHeight: 480},
		{name: "a small photo", file: photo.File{Width: 300, Height: 200}, edge: 480, expectedWidth: 300, expectedHeight: 200},
		{name: "a thin photo", file: photo.File{Width: 10000, Height: 2}, edge: 480, expectedWidth: 480, expectedHeight: 1},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Fit is called,
		then it returns the scaled size`, func(t *testing.T) {
			t.Parallel()

			width, height := tt.file.Fit(tt.edge)

			require.Equal(t, tt.expectedWidth, width)
			require.Equal(t, tt.expectedHeight, height)
		})
	}
}
