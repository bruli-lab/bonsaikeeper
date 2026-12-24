package photo

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxBytes         = 20 << 20
	MaxPixels        = 50_000_000
	MaxCaptionLength = 300
	MediumEdge       = 1600
	ThumbEdge        = 480
	DateLayout       = time.DateOnly
)

type Format string

const (
	JPEG Format = "jpeg"
	PNG  Format = "png"
	WebP Format = "webp"
)

var Formats = []Format{JPEG, PNG, WebP}

func ParseFormat(value string) (Format, error) {
	for _, f := range Formats {
		if string(f) == value {
			return f, nil
		}
	}
	return "", ErrUnsupportedFormat
}

func (f Format) String() string { return string(f) }

func (f Format) Extension() string {
	if f == JPEG {
		return "jpg"
	}
	return string(f)
}

func (f Format) ContentType() string { return "image/" + string(f) }

type Size string

const (
	Thumb    Size = "thumb"
	Medium   Size = "medium"
	Original Size = "original"
)

var Sizes = []Size{Thumb, Medium, Original}

func ParseSize(value string) (Size, error) {
	for _, s := range Sizes {
		if string(s) == value {
			return s, nil
		}
	}
	return "", ErrInvalidSize
}

func (s Size) String() string { return string(s) }

type File struct {
	Format Format
	Width  int
	Height int
	Bytes  int64
}

func (f File) validate() error {
	if _, err := ParseFormat(f.Format.String()); err != nil {
		return err
	}
	switch {
	case f.Width < 1 || f.Height < 1:
		return ErrInvalidImage
	case f.Bytes < 1 || f.Bytes > MaxBytes:
		return ErrTooLarge
	case int64(f.Width)*int64(f.Height) > MaxPixels:
		return ErrTooManyPixels
	}
	return nil
}

func (f File) Fit(edge int) (width, height int) {
	longest := max(f.Width, f.Height)
	if longest <= edge {
		return f.Width, f.Height
	}
	return max(1, f.Width*edge/longest), max(1, f.Height*edge/longest)
}

type Caption struct{ value string }

func ParseCaption(value string) (Caption, error) {
	value = strings.Join(strings.Fields(value), " ")
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxCaptionLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return Caption{}, ErrInvalidCaption
	}
	return Caption{value: value}, nil
}

func (c Caption) String() string { return c.value }

type Date struct{ value time.Time }

func ParseDate(value string) (Date, error) {
	parsed, err := time.Parse(DateLayout, strings.TrimSpace(value))
	if err != nil {
		return Date{}, ErrInvalidTakenOn
	}
	return Date{value: parsed}, nil
}

func DateOf(t time.Time) Date {
	return Date{value: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

func (d Date) IsZero() bool { return d.value.IsZero() }

func (d Date) Time() time.Time { return d.value }

func (d Date) After(other Date) bool { return d.value.After(other.value) }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.value.Format(DateLayout)
}
