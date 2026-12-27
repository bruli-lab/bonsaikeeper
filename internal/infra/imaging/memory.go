package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"golang.org/x/image/riff"
)

const (
	maxProcessingBytes = 570_000_000

	scalerBytesPerPixel       = 32
	jpegBytesPerCoefficient   = 4
	jpegMaxSamplesPerPixel    = 4
	jpegFrameComponentsOffset = 9
	pngInterlaceOffset        = 28
)

var webpLossyChunk = riff.FourCC{'V', 'P', '8', ' '}

type pixelCost struct {
	decoding int64
	decoded  int64
}

func processingBytes(data []byte, format photo.Format, cfg *image.Config) int64 {
	pixels := int64(cfg.Width) * int64(cfg.Height)
	cost := costPerPixel(data, format, cfg.ColorModel)
	file := photo.File{Width: cfg.Width, Height: cfg.Height}
	mediumWidth, _ := file.Fit(photo.MediumEdge)
	scaler := int64(mediumWidth) * int64(cfg.Height) * scalerBytesPerPixel
	return max(pixels*cost.decoding, pixels*cost.decoded+scaler)
}

func costPerPixel(data []byte, format photo.Format, model color.Model) pixelCost {
	switch format {
	case photo.JPEG:
		return jpegCost(data, model)
	case photo.PNG:
		return pngCost(data, model)
	default:
		return webpCost(data)
	}
}

func jpegCost(data []byte, model color.Model) pixelCost {
	cost := pixelCost{decoding: 8, decoded: 4}
	switch model {
	case color.GrayModel:
		cost = pixelCost{decoding: 1, decoded: 1}
	case color.YCbCrModel:
		cost = pixelCost{decoding: 3, decoded: 3}
	}
	cost.decoding += jpegCoefficientsPerPixel(data) * jpegBytesPerCoefficient
	return cost
}

func jpegCoefficientsPerPixel(data []byte) int64 {
	for start := 2; start+4 <= len(data) && data[start] == 0xFF; {
		marker := data[start+1]
		if marker == 0xC0 || marker == 0xC1 {
			return 0
		}
		if marker == 0xC2 {
			return jpegSamplesPerPixel(data[start:])
		}
		if marker < 0xC4 || marker == 0xFF || (marker >= 0xD0 && marker <= 0xDA) {
			break
		}
		start += 2 + int(binary.BigEndian.Uint16(data[start+2:]))
	}
	return jpegMaxSamplesPerPixel
}

func jpegSamplesPerPixel(frame []byte) int64 {
	if len(frame) <= jpegFrameComponentsOffset {
		return jpegMaxSamplesPerPixel
	}
	components := int(frame[jpegFrameComponentsOffset])
	factors := frame[jpegFrameComponentsOffset+1:]
	if len(factors) < 3*components {
		return jpegMaxSamplesPerPixel
	}
	var samples, maxHorizontal, maxVertical int64
	for i := range components {
		horizontal, vertical := int64(factors[3*i+1]>>4), int64(factors[3*i+1]&0x0F)
		samples += horizontal * vertical
		maxHorizontal, maxVertical = max(maxHorizontal, horizontal), max(maxVertical, vertical)
	}
	area := maxHorizontal * maxVertical
	if area == 0 {
		return jpegMaxSamplesPerPixel
	}
	return (samples + area - 1) / area
}

func pngCost(data []byte, model color.Model) pixelCost {
	bytesPerPixel := int64(4)
	switch model {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		bytesPerPixel = 8
	}
	cost := pixelCost{decoding: bytesPerPixel, decoded: bytesPerPixel}
	if data[pngInterlaceOffset] != 0 {
		cost.decoding *= 2
	}
	return cost
}

func webpCost(data []byte) pixelCost {
	if webpIsLossy(data) {
		return pixelCost{decoding: 2, decoded: 2}
	}
	return pixelCost{decoding: 8, decoded: 4}
}

func webpIsLossy(data []byte) bool {
	_, chunks, err := riff.NewReader(bytes.NewReader(data))
	if err != nil {
		return false
	}
	for {
		id, _, _, err := chunks.Next()
		if err != nil {
			return false
		}
		switch id {
		case webpLossyChunk:
			return true
		case riff.FourCC{'V', 'P', '8', 'L'}, riff.FourCC{'A', 'L', 'P', 'H'}:
			return false
		}
	}
}
