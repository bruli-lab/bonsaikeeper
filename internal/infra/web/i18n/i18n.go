package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/language"
)

//go:embed locales/*.json
var locales embed.FS

type UnsupportedLocaleError struct {
	locale string
}

func (e UnsupportedLocaleError) Error() string {
	return fmt.Sprintf("unsupported locale %q", e.locale)
}

type MissingKeysError struct {
	locale string
	keys   []string
}

func (e MissingKeysError) Error() string {
	return fmt.Sprintf("locale %q is missing the keys: %s", e.locale, strings.Join(e.keys, ", "))
}

type Bundle struct {
	catalogs map[string]map[string]string
	codes    []string
	matcher  language.Matcher
}

func NewBundle(defaultLocale string) (*Bundle, error) {
	catalogs, err := loadCatalogs()
	if err != nil {
		return nil, err
	}
	if _, ok := catalogs[defaultLocale]; !ok {
		return nil, UnsupportedLocaleError{locale: defaultLocale}
	}
	if err := checkKeys(catalogs, defaultLocale); err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(catalogs))
	for code := range catalogs {
		if code != defaultLocale {
			codes = append(codes, code)
		}
	}
	slices.Sort(codes)
	codes = append([]string{defaultLocale}, codes...)
	tags := make([]language.Tag, 0, len(codes))
	for _, code := range codes {
		tags = append(tags, language.Make(code))
	}
	return &Bundle{catalogs: catalogs, codes: codes, matcher: language.NewMatcher(tags)}, nil
}

func (b *Bundle) Locales() []string {
	return slices.Clone(b.codes)
}

func (b *Bundle) Supports(locale string) bool {
	_, ok := b.catalogs[locale]
	return ok
}

func (b *Bundle) Localizer(preferred, acceptLanguage string) Localizer {
	if b.Supports(preferred) {
		return b.localizer(preferred)
	}
	tags, _, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil || len(tags) == 0 {
		return b.localizer(b.codes[0])
	}
	_, index, confidence := b.matcher.Match(tags...)
	if confidence == language.No {
		return b.localizer(b.codes[0])
	}
	return b.localizer(b.codes[index])
}

func (b *Bundle) localizer(code string) Localizer {
	return Localizer{locale: code, messages: b.catalogs[code]}
}

type Localizer struct {
	locale   string
	messages map[string]string
}

func (l Localizer) Locale() string {
	return l.locale
}

func (l Localizer) Num(value float64) string {
	formatted := strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
	if l.locale == "en" {
		return formatted
	}
	return strings.Replace(formatted, ".", ",", 1)
}

func (l Localizer) T(key string, args ...any) string {
	message, ok := l.messages[key]
	if !ok {
		return key
	}
	if len(args) == 0 {
		return message
	}
	return fmt.Sprintf(message, args...)
}

func loadCatalogs() (map[string]map[string]string, error) {
	files, err := fs.Glob(locales, "locales/*.json")
	if err != nil {
		return nil, fmt.Errorf("failed to list the locales: %w", err)
	}
	catalogs := make(map[string]map[string]string, len(files))
	for _, file := range files {
		data, err := locales.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("failed to read locale %s: %w", file, err)
		}
		var messages map[string]string
		if err = json.Unmarshal(data, &messages); err != nil {
			return nil, fmt.Errorf("failed to parse locale %s: %w", file, err)
		}
		catalogs[strings.TrimSuffix(path.Base(file), ".json")] = messages
	}
	return catalogs, nil
}

func checkKeys(catalogs map[string]map[string]string, reference string) error {
	for code, messages := range catalogs {
		if missing := missingKeys(catalogs[reference], messages); len(missing) > 0 {
			return MissingKeysError{locale: code, keys: missing}
		}
		if missing := missingKeys(messages, catalogs[reference]); len(missing) > 0 {
			return MissingKeysError{locale: reference, keys: missing}
		}
	}
	return nil
}

func missingKeys(from, in map[string]string) []string {
	var missing []string
	for key := range from {
		if _, ok := in[key]; !ok {
			missing = append(missing, key)
		}
	}
	slices.Sort(missing)
	return missing
}
