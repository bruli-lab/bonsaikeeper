package i18n_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/stretchr/testify/require"
)

func TestNewBundle(t *testing.T) {
	t.Parallel()
	t.Run(`Given the embedded catalogs,
	when NewBundle function is called with a supported default locale,
	then it returns a bundle with the default locale first`, func(t *testing.T) {
		t.Parallel()

		bundle, err := i18n.NewBundle("en")

		require.NoError(t, err)
		require.Equal(t, []string{"en", "ca"}, bundle.Locales())
		require.True(t, bundle.Supports("ca"))
		require.False(t, bundle.Supports("fr"))
	})

	t.Run(`Given the embedded catalogs,
	when NewBundle function is called with an unsupported default locale,
	then it returns an unsupported locale error`, func(t *testing.T) {
		t.Parallel()

		_, err := i18n.NewBundle("fr")

		require.IsType(t, i18n.UnsupportedLocaleError{}, err)
	})
}

func TestBundle_Localizer(t *testing.T) {
	t.Parallel()
	bundle, err := i18n.NewBundle("ca")
	require.NoError(t, err)

	tests := []struct {
		name, preferred, acceptLanguage, expected string
	}{
		{name: "a supported preferred locale", preferred: "en", acceptLanguage: "ca", expected: "en"},
		{name: "an unsupported preferred locale and an English browser", preferred: "fr", acceptLanguage: "en-GB,en;q=0.9", expected: "en"},
		{name: "a browser asking for Spanish first and Catalan second", acceptLanguage: "es-ES,ca;q=0.8", expected: "ca"},
		{name: "a browser asking for an unsupported language", acceptLanguage: "ja", expected: "ca"},
		{name: "an invalid Accept-Language header", acceptLanguage: ";;;", expected: "ca"},
		{name: "no preference at all", expected: "ca"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Localizer method is called,
		then it returns the `+tt.expected+` localizer`, func(t *testing.T) {
			t.Parallel()

			localizer := bundle.Localizer(tt.preferred, tt.acceptLanguage)

			require.Equal(t, tt.expected, localizer.Locale())
		})
	}
}

func TestLocalizer_T(t *testing.T) {
	t.Parallel()
	bundle, err := i18n.NewBundle("ca")
	require.NoError(t, err)

	tests := []struct {
		name, locale, key, expected string
	}{
		{name: "a Catalan key", locale: "ca", key: "nav.trees", expected: "Arbres"},
		{name: "an English key", locale: "en", key: "nav.trees", expected: "Trees"},
		{name: "a missing key", locale: "en", key: "nav.unknown", expected: "nav.unknown"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when T method is called,
		then it returns `+tt.expected, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.expected, bundle.Localizer(tt.locale, "").T(tt.key))
		})
	}
}
