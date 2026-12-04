package work_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/stretchr/testify/require"
)

func template(scope string, from, to work.MonthDay) *work.Template {
	return work.RestoreTemplate(&work.TemplateData{Scope: scope, Kind: work.Pinching, From: from, To: to})
}

func TestTemplate_Matches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, scope, species string
		expected             bool
	}{
		{name: "the same species", scope: "Pinus thunbergii", species: "Pinus thunbergii", expected: true},
		{name: "a cultivar", scope: "Pinus thunbergii", species: "Pinus thunbergii 'Kotobuki'", expected: true},
		{name: "another case and spaces", scope: "Pinus thunbergii", species: "  pinus   THUNBERGII ", expected: true},
		{name: "another species of the genus", scope: "Pinus thunbergii", species: "Pinus sylvestris"},
		{name: "a longer species name", scope: "Pinus thunbergii", species: "Pinus thunbergiiana"},
		{name: "only the genus", scope: "Pinus thunbergii", species: "Pinus"},
		{name: "a genus template", scope: "Juniperus", species: "Juniperus chinensis", expected: true},
		{name: "another genus", scope: "Juniperus", species: "Quercus suber"},
	}
	for _, tt := range tests {
		t.Run(`Given a template of `+tt.scope+` and `+tt.name+`,
		when Matches method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			tmpl := template(tt.scope, work.MonthDay{Month: time.June, Day: 15}, work.MonthDay{Month: time.July, Day: 15})

			require.Equal(t, tt.expected, tmpl.Matches(tt.species))
		})
	}
}

func TestTemplate_SuggestedDate(t *testing.T) {
	t.Parallel()
	mekiri := [2]work.MonthDay{{Month: time.June, Day: 15}, {Month: time.July, Day: 15}}
	winter := [2]work.MonthDay{{Month: time.December, Day: 1}, {Month: time.January, Day: 31}}
	tests := []struct {
		name     string
		span     [2]work.MonthDay
		today    string
		expected string
	}{
		{name: "before the range", span: mekiri, today: "2026-03-01", expected: "2026-06-30"},
		{name: "inside the range before its middle", span: mekiri, today: "2026-06-20", expected: "2026-06-30"},
		{name: "inside the range after its middle", span: mekiri, today: "2026-07-10", expected: "2026-07-10"},
		{name: "after the range", span: mekiri, today: "2026-12-04", expected: "2027-06-30"},
		{name: "a range across the new year in autumn", span: winter, today: "2026-10-01", expected: "2026-12-31"},
		{name: "a range across the new year in January", span: winter, today: "2027-01-10", expected: "2027-01-10"},
		{name: "a range across the new year in spring", span: winter, today: "2027-04-01", expected: "2027-12-31"},
	}
	for _, tt := range tests {
		t.Run(`Given a template and a day `+tt.name+`,
		when SuggestedDate method is called,
		then it returns the expected date`, func(t *testing.T) {
			t.Parallel()

			tmpl := template("Pinus thunbergii", tt.span[0], tt.span[1])

			require.Equal(t, tt.expected, tmpl.SuggestedDate(date(t, tt.today)).String())
		})
	}
}
