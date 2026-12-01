package imaging_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"os"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/imaging"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

type rgb struct{ r, g, b int }

var (
	redTop    = rgb{200, 40, 40}
	redBottom = rgb{200, 40, 220}
	greenTop  = rgb{40, 160, 60}
)

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	require.NoError(t, err)
	return data
}

func withSegment(data, payload []byte) []byte {
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2))
	out := append([]byte{}, data[:2]...)
	out = append(out, segment...)
	out = append(out, payload...)
	return append(out, data[2:]...)
}

func withHugeFrame(data []byte) []byte {
	out := append([]byte{}, data...)
	i := bytes.Index(out, []byte{0xFF, 0xC0})
	binary.BigEndian.PutUint16(out[i+5:], 6000)
	binary.BigEndian.PutUint16(out[i+7:], 10000)
	return out
}

func requireColor(t *testing.T, img image.Image, x, y int, expected rgb) {
	t.Helper()
	r, g, b, _ := img.At(x, y).RGBA()
	got := rgb{int(r >> 8), int(g >> 8), int(b >> 8)}
	require.InDelta(t, expected.r, got.r, 40, "red at %d,%d: %v", x, y, got)
	require.InDelta(t, expected.g, got.g, 40, "green at %d,%d: %v", x, y, got)
	require.InDelta(t, expected.b, got.b, 40, "blue at %d,%d: %v", x, y, got)
}

func TestProcessor_Process(t *testing.T) {
	t.Parallel()
	taken := time.Date(2025, time.March, 8, 17, 45, 10, 0, time.UTC)
	tests := []struct {
		name            string
		data            func(t *testing.T) []byte
		expectedErr     error
		expectedFile    photo.File
		expectedTakenAt time.Time
		expectedMedium  image.Point
		expectedThumb   image.Point
		corners         [2]rgb
	}{
		{name: "a file over the limit", data: func(*testing.T) []byte { return make([]byte, photo.MaxBytes+1) }, expectedErr: photo.ErrTooLarge},
		{name: "a HEIC photo", data: func(*testing.T) []byte { return []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic") }, expectedErr: photo.ErrUnsupportedFormat},
		{name: "a GIF image", data: func(*testing.T) []byte { return []byte("GIF89a\x01\x00\x01\x00") }, expectedErr: photo.ErrUnsupportedFormat},
		{name: "a text file", data: func(*testing.T) []byte { return []byte("not an image at all") }, expectedErr: photo.ErrInvalidImage},
		{
			name: "a truncated JPEG", data: func(*testing.T) []byte { return fixtures.JPEG(fixtures.ImageOptions{Width: 64, Height: 64})[:200] },
			expectedErr: photo.ErrInvalidImage,
		},
		{
			name: "a JPEG with too many pixels", data: func(*testing.T) []byte {
				return withHugeFrame(fixtures.JPEG(fixtures.ImageOptions{Width: 16, Height: 16}))
			},
			expectedErr: photo.ErrTooManyPixels,
		},
		{
			name: "a large JPEG without EXIF", data: func(*testing.T) []byte { return fixtures.JPEG(fixtures.ImageOptions{Width: 2000, Height: 1000}) },
			expectedFile: photo.File{Format: photo.JPEG, Width: 2000, Height: 1000}, expectedMedium: image.Pt(1600, 800), expectedThumb: image.Pt(480, 240),
			corners: [2]rgb{redTop, greenTop},
		},
		{
			name: "a JPEG rotated 90 degrees clockwise", data: func(*testing.T) []byte {
				return fixtures.JPEG(fixtures.ImageOptions{Width: 40, Height: 20, Orientation: 6, TakenAt: taken})
			},
			expectedFile: photo.File{Format: photo.JPEG, Width: 20, Height: 40}, expectedTakenAt: taken,
			expectedMedium: image.Pt(20, 40), expectedThumb: image.Pt(20, 40), corners: [2]rgb{redBottom, redTop},
		},
		{
			name: "a JPEG upside down with big endian EXIF", data: func(*testing.T) []byte {
				return fixtures.JPEG(fixtures.ImageOptions{Width: 40, Height: 20, Orientation: 3, TakenAt: taken, BigEndian: true})
			},
			expectedFile: photo.File{Format: photo.JPEG, Width: 40, Height: 20}, expectedTakenAt: taken,
			expectedMedium: image.Pt(40, 20), expectedThumb: image.Pt(40, 20), corners: [2]rgb{{40, 160, 220}, {200, 40, 220}},
		},
		{
			name: "a JPEG with broken EXIF", data: func(*testing.T) []byte {
				return withSegment(fixtures.JPEG(fixtures.ImageOptions{Width: 40, Height: 20}), []byte("Exif\x00\x00II*\x00\xff\xff\xff\x7f"))
			},
			expectedFile: photo.File{Format: photo.JPEG, Width: 40, Height: 20}, expectedMedium: image.Pt(40, 20), expectedThumb: image.Pt(40, 20),
			corners: [2]rgb{redTop, greenTop},
		},
		{
			name: "a PNG", data: func(*testing.T) []byte { return fixtures.PNG(30, 20) },
			expectedFile: photo.File{Format: photo.PNG, Width: 30, Height: 20}, expectedMedium: image.Pt(30, 20), expectedThumb: image.Pt(30, 20),
			corners: [2]rgb{redTop, greenTop},
		},
		{
			name: "a WebP rotated 90 degrees counterclockwise", data: func(t *testing.T) []byte {
				t.Helper()
				return readFile(t, "testdata/rotated.webp")
			},
			expectedFile: photo.File{Format: photo.WebP, Width: 40, Height: 60}, expectedTakenAt: time.Date(2024, time.September, 15, 8, 5, 0, 0, time.UTC),
			expectedMedium: image.Pt(40, 60), expectedThumb: image.Pt(40, 60), corners: [2]rgb{greenTop, {40, 160, 220}},
		},
		{
			name: "a lossy WebP without EXIF", data: func(t *testing.T) []byte {
				t.Helper()
				return readFile(t, "testdata/plain.webp")
			},
			expectedFile: photo.File{Format: photo.WebP, Width: 60, Height: 40}, expectedMedium: image.Pt(60, 40), expectedThumb: image.Pt(60, 40),
			corners: [2]rgb{redTop, greenTop},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Process method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			data := tt.data(t)

			result, err := imaging.NewProcessor(2, noop.NewTracerProvider().Tracer("test")).Process(t.Context(), data)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			expected := tt.expectedFile
			expected.Bytes = int64(len(data))
			require.Equal(t, expected, result.File)
			require.Equal(t, tt.expectedTakenAt, result.TakenAt)
			medium, err := jpeg.Decode(bytes.NewReader(result.Medium))
			require.NoError(t, err)
			require.Equal(t, tt.expectedMedium, medium.Bounds().Size())
			thumb, err := jpeg.Decode(bytes.NewReader(result.Thumb))
			require.NoError(t, err)
			require.Equal(t, tt.expectedThumb, thumb.Bounds().Size())
			size := medium.Bounds().Size()
			requireColor(t, medium, 2, 2, tt.corners[0])
			requireColor(t, medium, size.X-3, 2, tt.corners[1])
		})
	}
}
