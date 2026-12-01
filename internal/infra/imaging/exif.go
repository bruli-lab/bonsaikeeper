package imaging

import (
	"bytes"
	"encoding/binary"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
)

const (
	tagOrientation       = 0x0112
	tagDateTime          = 0x0132
	tagExifIFD           = 0x8769
	tagDateTimeOriginal  = 0x9003
	tagDateTimeDigitized = 0x9004
	typeASCII            = 2
	typeShort            = 3
	typeLong             = 4
	ifdEntrySize         = 12
	exifDateLayout       = "2006:01:02 15:04:05"
)

var exifPrefix = []byte("Exif\x00\x00")

type exifInfo struct {
	orientation int
	takenAt     time.Time
}

func readEXIF(data []byte, format photo.Format) exifInfo {
	var tiff []byte
	switch format {
	case photo.JPEG:
		tiff = jpegEXIF(data)
	case photo.PNG:
		tiff = pngEXIF(data)
	case photo.WebP:
		tiff = webpEXIF(data)
	}
	return parseTIFF(tiff)
}

func jpegEXIF(data []byte) []byte {
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return nil
		}
		marker := data[i+1]
		switch {
		case marker == 0xFF:
			i++
			continue
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8):
			i += 2
			continue
		case marker == 0xDA || marker == 0xD9:
			return nil
		}
		length := int(binary.BigEndian.Uint16(data[i+2:]))
		if length < 2 || i+2+length > len(data) {
			return nil
		}
		segment := data[i+4 : i+2+length]
		if marker == 0xE1 && bytes.HasPrefix(segment, exifPrefix) {
			return segment[len(exifPrefix):]
		}
		i += 2 + length
	}
	return nil
}

func pngEXIF(data []byte) []byte {
	for i := 8; i+8 <= len(data); {
		length := int(binary.BigEndian.Uint32(data[i:]))
		kind := string(data[i+4 : i+8])
		if length < 0 || i+12+length > len(data) || kind == "IDAT" {
			return nil
		}
		if kind == "eXIf" {
			return data[i+8 : i+8+length]
		}
		i += 12 + length
	}
	return nil
}

func webpEXIF(data []byte) []byte {
	for i := 12; i+8 <= len(data); {
		kind := string(data[i : i+4])
		length := int(binary.LittleEndian.Uint32(data[i+4:]))
		if length < 0 || i+8+length > len(data) {
			return nil
		}
		if kind == "EXIF" {
			return bytes.TrimPrefix(data[i+8:i+8+length], exifPrefix)
		}
		i += 8 + length + length%2
	}
	return nil
}

func parseTIFF(b []byte) exifInfo {
	info := exifInfo{orientation: 1}
	if len(b) < 8 {
		return info
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return info
	}
	if order.Uint16(b[2:]) != 42 {
		return info
	}
	dateTime, exifOffset := readMainIFD(b, order, &info)
	original, digitized := readExifIFD(b, order, exifOffset)
	for _, candidate := range []time.Time{original, digitized, dateTime} {
		if !candidate.IsZero() {
			info.takenAt = candidate
			break
		}
	}
	return info
}

func readMainIFD(b []byte, order binary.ByteOrder, info *exifInfo) (dateTime time.Time, exifOffset int) {
	exifOffset = -1
	forEachEntry(b, order, int(order.Uint32(b[4:])), func(tag, kind uint16, count uint32, entry []byte) {
		switch {
		case tag == tagOrientation && kind == typeShort:
			if v := int(order.Uint16(entry[8:])); v >= 1 && v <= 8 {
				info.orientation = v
			}
		case tag == tagExifIFD && kind == typeLong:
			exifOffset = int(order.Uint32(entry[8:]))
		case tag == tagDateTime && kind == typeASCII:
			dateTime = exifTime(asciiValue(b, order, count, entry))
		}
	})
	return dateTime, exifOffset
}

func readExifIFD(b []byte, order binary.ByteOrder, offset int) (original, digitized time.Time) {
	if offset < 0 {
		return time.Time{}, time.Time{}
	}
	forEachEntry(b, order, offset, func(tag, kind uint16, count uint32, entry []byte) {
		if kind != typeASCII {
			return
		}
		switch tag {
		case tagDateTimeOriginal:
			original = exifTime(asciiValue(b, order, count, entry))
		case tagDateTimeDigitized:
			digitized = exifTime(asciiValue(b, order, count, entry))
		}
	})
	return original, digitized
}

func forEachEntry(b []byte, order binary.ByteOrder, offset int, visit func(tag, kind uint16, count uint32, entry []byte)) {
	if offset < 8 || offset+2 > len(b) {
		return
	}
	n := int(order.Uint16(b[offset:]))
	for k := range n {
		start := offset + 2 + k*ifdEntrySize
		if start+ifdEntrySize > len(b) {
			return
		}
		entry := b[start : start+ifdEntrySize]
		visit(order.Uint16(entry), order.Uint16(entry[2:]), order.Uint32(entry[4:]), entry)
	}
}

func asciiValue(b []byte, order binary.ByteOrder, count uint32, entry []byte) string {
	if count <= 4 {
		return string(entry[8 : 8+count])
	}
	offset := int64(order.Uint32(entry[8:]))
	if offset+int64(count) > int64(len(b)) {
		return ""
	}
	return string(b[offset : offset+int64(count)])
}

func exifTime(value string) time.Time {
	parsed, err := time.Parse(exifDateLayout, strings.TrimRight(value, "\x00 "))
	if err != nil || parsed.Year() < 1900 {
		return time.Time{}
	}
	return parsed
}
