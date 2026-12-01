package fixtures

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"time"
)

type ImageOptions struct {
	Width       int
	Height      int
	Orientation uint16
	TakenAt     time.Time
	BigEndian   bool
}

func Picture(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			c := color.NRGBA{R: 200, G: 40, B: 40, A: 255}
			if x >= width/2 {
				c = color.NRGBA{R: 40, G: 160, B: 60, A: 255}
			}
			if y >= height/2 {
				c.B = 220
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func JPEG(opts ImageOptions) []byte {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, Picture(opts.Width, opts.Height), &jpeg.Options{Quality: 90}); err != nil {
		panic(err)
	}
	data := buf.Bytes()
	tiff := EXIF(opts)
	if tiff == nil {
		return data
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2))
	out := append([]byte{}, data[:2]...)
	out = append(out, segment...)
	out = append(out, payload...)
	return append(out, data[2:]...)
}

func PNG(width, height int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, Picture(width, height)); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func EXIF(opts ImageOptions) []byte {
	if opts.Orientation == 0 && opts.TakenAt.IsZero() {
		return nil
	}
	var order binary.ByteOrder = binary.LittleEndian
	header := []byte("II*\x00")
	if opts.BigEndian {
		order, header = binary.BigEndian, []byte("MM\x00*")
	}
	const ifd0Offset, exifOffset, dateOffset = 8, 38, 56
	out := make([]byte, dateOffset+20)
	copy(out, header)
	order.PutUint32(out[4:], ifd0Offset)
	order.PutUint16(out[ifd0Offset:], 2)
	entry := func(at int, tag, kind uint16, count, value uint32) {
		order.PutUint16(out[at:], tag)
		order.PutUint16(out[at+2:], kind)
		order.PutUint32(out[at+4:], count)
		if kind == 3 && count == 1 {
			order.PutUint16(out[at+8:], uint16(value))
			return
		}
		order.PutUint32(out[at+8:], value)
	}
	entry(ifd0Offset+2, 0x0112, 3, 1, uint32(max(opts.Orientation, 1)))
	entry(ifd0Offset+14, 0x8769, 4, 1, exifOffset)
	if opts.TakenAt.IsZero() {
		order.PutUint16(out[exifOffset:], 0)
		return out[:exifOffset+6]
	}
	order.PutUint16(out[exifOffset:], 1)
	entry(exifOffset+2, 0x9003, 2, 20, dateOffset)
	copy(out[dateOffset:], opts.TakenAt.Format("2006:01:02 15:04:05")+"\x00")
	return out
}
