package imaging_test

import (
	"encoding/binary"
	"hash/crc32"
	"runtime"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/imaging"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

const (
	squareEdge = 7071
	narrowEdge = 3000
	longEdge   = 16000

	baselineFrame    = 0xC0
	progressiveFrame = 0xC2

	rgbPNG  = 2
	rgbaPNG = 6
)

var (
	chroma420 = []byte{0x22, 0x11, 0x11}
	chroma444 = []byte{0x11, 0x11, 0x11}
	inks      = []byte{0x11, 0x11, 0x11, 0x11}
)

func hiddenBaselineFrame() []byte {
	const segmentBytes, frameOffset = 0xE200, 0xE1E2
	out := make([]byte, 3+segmentBytes)
	copy(out, []byte{0xFF, 0xFF, 0xE1, segmentBytes >> 8, segmentBytes & 0xFF})
	copy(out[2+frameOffset:], []byte{0xFF, baselineFrame, 0, 17, 8, 0, 1, 0, 1, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0})
	return out
}

func jpegHeader(frame byte, width, height int, sampling, prefix []byte) []byte {
	out := append([]byte{0xFF, 0xD8}, prefix...)
	out = append(out, 0xFF, 0xEE, 0, 14)
	out = append(out, "Adobe\x00\x64\x00\x00\x00\x00\x01"...)
	out = append(out, 0xFF, frame, 0, byte(8+3*len(sampling)), 8)
	out = binary.BigEndian.AppendUint16(out, uint16(height))
	out = binary.BigEndian.AppendUint16(out, uint16(width))
	out = append(out, byte(len(sampling)))
	for i, factors := range sampling {
		out = append(out, byte(i+1), factors, 0)
	}
	return append(out, 0xFF, 0xDA, 0, 2)
}

func pngHeader(width, height int, depth, colorType, interlace byte) []byte {
	chunk := []byte("IHDR")
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(width))
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(height))
	chunk = append(chunk, depth, colorType, 0, 0, interlace)
	out := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0D")
	out = append(out, chunk...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
}

type webpChunk struct {
	id   string
	data []byte
}

func webpFile(chunks ...webpChunk) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c.id...)
		body = binary.LittleEndian.AppendUint32(body, uint32(len(c.data)))
		body = append(body, c.data...)
	}
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

func webpCanvas(width, height int, flags byte) webpChunk {
	w, h := width-1, height-1
	return webpChunk{id: "VP8X", data: []byte{flags, 0, 0, 0, byte(w), byte(w >> 8), byte(w >> 16), byte(h), byte(h >> 8), byte(h >> 16)}}
}

func webpLossless(width, height int) webpChunk {
	size := binary.LittleEndian.AppendUint32(nil, uint32(width-1)|uint32(height-1)<<14)
	return webpChunk{id: "VP8L", data: append(append([]byte{0x2F}, size...), 0)}
}

func webpLossy(width, height int) webpChunk {
	data := []byte{0x10, 0, 0, 0x9D, 0x01, 0x2A}
	data = binary.LittleEndian.AppendUint16(data, uint16(width))
	return webpChunk{id: "VP8 ", data: binary.LittleEndian.AppendUint16(data, uint16(height))}
}

func TestProcessor_Process_MemoryBudget(t *testing.T) {
	t.Parallel()
	const alpha = 0x10
	tests := []struct {
		name        string
		data        []byte
		expectedErr error
	}{
		{name: "a 50 MP JPEG 4:2:0", data: jpegHeader(baselineFrame, squareEdge, squareEdge, chroma420, nil), expectedErr: photo.ErrInvalidImage},
		{name: "a 50 MP JPEG 4:4:4", data: jpegHeader(baselineFrame, squareEdge, squareEdge, chroma444, nil), expectedErr: photo.ErrInvalidImage},
		{name: "a 50 MP CMYK JPEG", data: jpegHeader(baselineFrame, squareEdge, squareEdge, inks, nil), expectedErr: photo.ErrInvalidImage},
		{name: "a 50 MP progressive JPEG 4:2:0", data: jpegHeader(progressiveFrame, squareEdge, squareEdge, chroma420, nil), expectedErr: photo.ErrInvalidImage},
		{name: "a 50 MP progressive JPEG 4:4:4", data: jpegHeader(progressiveFrame, squareEdge, squareEdge, chroma444, nil), expectedErr: photo.ErrTooDemanding},
		{name: "a 50 MP progressive CMYK JPEG", data: jpegHeader(progressiveFrame, squareEdge, squareEdge, inks, nil), expectedErr: photo.ErrTooDemanding},
		{
			name:        "a 50 MP progressive JPEG that hides a baseline frame behind a fill byte",
			data:        jpegHeader(progressiveFrame, squareEdge, squareEdge, chroma444, hiddenBaselineFrame()),
			expectedErr: photo.ErrTooDemanding,
		},
		{name: "a 12 MP progressive CMYK JPEG", data: jpegHeader(progressiveFrame, 4000, 3000, inks, nil), expectedErr: photo.ErrInvalidImage},
		{name: "a 50 MP PNG", data: pngHeader(squareEdge, squareEdge, 8, rgbPNG, 0), expectedErr: photo.ErrInvalidImage},
		{name: "a 50 MP PNG of 16 bits", data: pngHeader(squareEdge, squareEdge, 16, rgbaPNG, 0), expectedErr: photo.ErrTooDemanding},
		{name: "a narrow 48 MP PNG of 16 bits", data: pngHeader(narrowEdge, longEdge, 16, rgbaPNG, 0), expectedErr: photo.ErrInvalidImage},
		{name: "a narrow 48 MP interlaced PNG of 16 bits", data: pngHeader(narrowEdge, longEdge, 16, rgbaPNG, 1), expectedErr: photo.ErrTooDemanding},
		{name: "a 50 MP lossy WebP", data: webpFile(webpLossy(squareEdge, squareEdge)), expectedErr: photo.ErrInvalidImage},
		{
			name: "a 50 MP lossy WebP with metadata", data: webpFile(webpCanvas(squareEdge, squareEdge, 0), webpLossy(squareEdge, squareEdge)),
			expectedErr: photo.ErrInvalidImage,
		},
		{name: "a 50 MP lossless WebP", data: webpFile(webpLossless(squareEdge, squareEdge)), expectedErr: photo.ErrInvalidImage},
		{
			name: "a 50 MP WebP with transparency", data: webpFile(webpCanvas(squareEdge, squareEdge, alpha), webpChunk{id: "ALPH", data: []byte{1, 0}}),
			expectedErr: photo.ErrInvalidImage,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Process method is called,
		then it only decodes it if its memory fits in the budget`, func(t *testing.T) {
			t.Parallel()

			_, err := imaging.NewProcessor(1, noop.NewTracerProvider().Tracer("test")).Process(t.Context(), tt.data)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

func heapPeakOf(t *testing.T, run func()) uint64 {
	t.Helper()
	runtime.GC()
	stop, peak := make(chan struct{}), make(chan uint64)
	go func() {
		var highest uint64
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			highest = max(highest, stats.HeapInuse)
			select {
			case <-stop:
				peak <- highest
				return
			case <-ticker.C:
			}
		}
	}()
	run()
	close(stop)
	return <-peak
}

//nolint:paralleltest // It measures the memory of the whole process.
func TestProcessor_Process_FreesMemory(t *testing.T) {
	t.Run(`Given a photo that needs 60 MB to decode and 114 MB to resize,
	when Process method is called twice,
	then no step piles up on the memory of the previous one`, func(t *testing.T) {
		data := readFile(t, "testdata/progressive.jpg")
		processor := imaging.NewProcessor(1, noop.NewTracerProvider().Tracer("test"))

		peak := heapPeakOf(t, func() {
			for range 2 {
				_, err := processor.Process(t.Context(), data)
				require.NoError(t, err)
			}
		})

		require.Less(t, peak, uint64(163_000_000))
	})
}
