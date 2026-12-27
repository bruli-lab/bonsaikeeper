package imaging

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"runtime/debug"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	mediumQuality = 82
	thumbQuality  = 78
)

type Processor struct {
	tracer trace.Tracer
	slots  chan struct{}
}

func NewProcessor(concurrency int, tracer trace.Tracer) *Processor {
	return &Processor{tracer: tracer, slots: make(chan struct{}, max(1, concurrency))}
}

func (p *Processor) Process(ctx context.Context, data []byte) (*app.ProcessedImage, error) {
	ctx, span := p.tracer.Start(ctx, "Processor.Process", trace.WithAttributes(attribute.Int("photo.bytes", len(data))))
	defer span.End()
	if len(data) > photo.MaxBytes {
		return nil, recordError(span, photo.ErrTooLarge)
	}
	format, err := sniff(data)
	if err != nil {
		return nil, recordError(span, err)
	}
	select {
	case p.slots <- struct{}{}:
		defer func() {
			debug.FreeOSMemory()
			<-p.slots
		}()
	case <-ctx.Done():
		return nil, recordError(span, fmt.Errorf("waiting to process the image: %w", ctx.Err()))
	}
	img, err := decode(data, format)
	if err != nil {
		return nil, recordError(span, err)
	}
	debug.FreeOSMemory()
	info := readEXIF(data, format)
	bounds := img.Bounds()
	file := photo.File{Format: format, Width: bounds.Dx(), Height: bounds.Dy(), Bytes: int64(len(data))}
	if info.orientation >= 5 {
		file.Width, file.Height = file.Height, file.Width
	}
	medium := resize(img, rawSize(file, photo.MediumEdge, info.orientation))
	thumb := resize(medium, rawSize(file, photo.ThumbEdge, info.orientation))
	result := &app.ProcessedImage{File: file, TakenAt: info.takenAt}
	if result.Medium, err = encode(orient(medium, info.orientation), mediumQuality); err != nil {
		return nil, recordError(span, err)
	}
	if result.Thumb, err = encode(orient(thumb, info.orientation), thumbQuality); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(
		attribute.String("photo.format", format.String()), attribute.Int("photo.width", file.Width), attribute.Int("photo.height", file.Height),
		attribute.Int("photo.orientation", info.orientation),
	)
	span.SetStatus(codes.Ok, "image processed")
	return result, nil
}

func sniff(data []byte) (photo.Format, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return photo.JPEG, nil
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return photo.PNG, nil
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return photo.WebP, nil
	case len(data) >= 12 && string(data[4:8]) == "ftyp",
		bytes.HasPrefix(data, []byte("GIF8")),
		bytes.HasPrefix(data, []byte("II*\x00")),
		bytes.HasPrefix(data, []byte("MM\x00*")),
		bytes.HasPrefix(data, []byte("BM")):
		return "", photo.ErrUnsupportedFormat
	}
	return "", photo.ErrInvalidImage
}

func decode(data []byte, format photo.Format) (image.Image, error) {
	decodeConfig, decodeImage := jpeg.DecodeConfig, jpeg.Decode
	switch format {
	case photo.PNG:
		decodeConfig, decodeImage = png.DecodeConfig, png.Decode
	case photo.WebP:
		decodeConfig, decodeImage = webp.DecodeConfig, webp.Decode
	}
	cfg, err := decodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 {
		return nil, photo.ErrInvalidImage
	}
	if int64(cfg.Width)*int64(cfg.Height) > photo.MaxPixels {
		return nil, photo.ErrTooManyPixels
	}
	if processingBytes(data, format, &cfg) > maxProcessingBytes {
		return nil, photo.ErrTooDemanding
	}
	img, err := decodeImage(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", photo.ErrInvalidImage, err)
	}
	return img, nil
}

func rawSize(file photo.File, edge, orientation int) image.Point {
	width, height := file.Fit(edge)
	if orientation >= 5 {
		width, height = height, width
	}
	return image.Pt(width, height)
}

func resize(src image.Image, size image.Point) *image.RGBA {
	dst := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func orient(src *image.RGBA, orientation int) *image.RGBA {
	if orientation <= 1 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	size := image.Pt(w, h)
	if orientation >= 5 {
		size = image.Pt(h, w)
	}
	dst := image.NewRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			sx, sy := sourcePoint(orientation, x, y, w, h)
			copy(dst.Pix[dst.PixOffset(x, y):dst.PixOffset(x, y)+4], src.Pix[src.PixOffset(sx, sy):src.PixOffset(sx, sy)+4])
		}
	}
	return dst
}

func sourcePoint(orientation, x, y, w, h int) (sx, sy int) {
	switch orientation {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return y, h - 1 - x
	case 7:
		return w - 1 - y, h - 1 - x
	case 8:
		return w - 1 - y, x
	}
	return x, y
}

func encode(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("failed to encode the image: %w", err)
	}
	return buf.Bytes(), nil
}

func recordError(span trace.Span, err error) error {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return err
}
