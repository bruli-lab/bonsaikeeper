package health_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	now     = time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC)
	today   = health.DateOf(now)
	ownerID = uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f")
	pine    = uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a")
	maple   = uuid.New()
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func date(value string) health.Date { return must(health.ParseDate(value)) }

func details(noticedOn string) health.CaseDetails {
	return health.CaseDetails{
		NoticedOn: date(noticedOn),
		Symptoms:  must(health.ParseText("Yellow needles.", health.MaxSymptomsLength, health.ErrInvalidSymptoms)),
		Parts:     must(health.ParseParts([]string{"needles", "shoots"})),
	}
}

func suspected() health.Diagnosis {
	return must(health.NewDiagnosis(health.Fungus, fixtures.DefaultProblemID, "", health.Suspected))
}

func TestNewCase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		ownerID     uuid.UUID
		trees       []uuid.UUID
		noticedOn   string
		diagnosis   health.Diagnosis
		expectedErr error
	}{
		{name: "no owner", trees: []uuid.UUID{pine}, noticedOn: "2026-12-01", diagnosis: suspected(), expectedErr: health.ErrInvalidOwner},
		{name: "no trees", ownerID: ownerID, noticedOn: "2026-12-01", diagnosis: suspected(), expectedErr: health.ErrInvalidTrees},
		{name: "a nil tree", ownerID: ownerID, trees: []uuid.UUID{uuid.Nil}, noticedOn: "2026-12-01", diagnosis: suspected(), expectedErr: health.ErrInvalidTrees},
		{name: "noticed tomorrow", ownerID: ownerID, trees: []uuid.UUID{pine}, noticedOn: "2026-12-04", diagnosis: suspected(), expectedErr: health.ErrInvalidNoticedOn},
		{name: "no diagnosis", ownerID: ownerID, trees: []uuid.UUID{pine}, noticedOn: "2026-12-01", expectedErr: health.ErrInvalidKind},
		{name: "a valid case", ownerID: ownerID, trees: []uuid.UUID{pine, maple, pine}, noticedOn: "2026-12-03", diagnosis: suspected()},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewCase function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			d := details(tt.noticedOn)

			c, err := health.NewCase(fixtures.DefaultCaseID, tt.ownerID, tt.trees, &d, tt.diagnosis, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, fixtures.DefaultCaseID, c.ID())
			require.True(t, c.OwnedBy(ownerID))
			require.True(t, c.IsOpen())
			require.Equal(t, []uuid.UUID{pine, maple}, c.TreeIDs())
			require.True(t, c.Includes(maple))
			require.False(t, c.Includes(uuid.New()))
			require.Equal(t, d, c.Data().Details)
			require.Equal(t, tt.diagnosis, c.Diagnosis())
			require.Equal(t, []health.Part{health.Needles, health.Shoots}, c.Data().Details.Parts.List())
		})
	}
}

func TestNewDiagnosis(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		kind        health.Kind
		problemID   uuid.UUID
		problemName string
		certainty   health.Certainty
		expectedErr error
	}{
		{name: "an unknown kind", kind: "virus", certainty: health.Suspected, expectedErr: health.ErrInvalidKind},
		{name: "an unknown certainty", kind: health.Pest, certainty: "maybe", expectedErr: health.ErrInvalidCertainty},
		{
			name: "both a problem and a name", kind: health.Pest, problemID: uuid.New(), problemName: "Scale", certainty: health.Suspected,
			expectedErr: health.ErrInvalidDiagnosis,
		},
		{name: "a name with a control character", kind: health.Pest, problemName: "Scale\x00", certainty: health.Suspected, expectedErr: health.ErrInvalidProblemName},
		{name: "a free name", kind: health.Pest, problemName: "  Thrips  ", certainty: health.Confirmed},
		{name: "an unknown problem", kind: health.Unknown, certainty: health.Suspected},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewDiagnosis function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			d, err := health.NewDiagnosis(tt.kind, tt.problemID, tt.problemName, tt.certainty)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.kind, d.Kind)
			require.False(t, d.IsZero())
			if tt.problemName != "" {
				require.Equal(t, "Thrips", d.ProblemName)
			}
		})
	}
}

func TestCase_Update(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case,
	when Update method is called with other trees and details,
	then it keeps them`, func(t *testing.T) {
		t.Parallel()
		c := fixtures.CaseBuilder{}.Build()
		d := details("2026-11-30")

		err := c.Update([]uuid.UUID{maple}, &d, today, now)

		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{maple}, c.TreeIDs())
		require.Equal(t, d, c.Data().Details)
		require.Equal(t, now, c.Data().UpdatedAt)
	})

	t.Run(`Given a closed case,
	when Update method is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		c := fixtures.CaseBuilder{ClosedOn: new("2026-12-02")}.Build()
		d := details("2026-11-30")

		require.ErrorIs(t, c.Update([]uuid.UUID{maple}, &d, today, now), health.ErrCaseClosed)
	})
}

func TestCase_Diagnose(t *testing.T) {
	t.Parallel()
	confirmed := must(health.NewDiagnosis(health.Fungus, fixtures.DefaultProblemID, "", health.Confirmed))
	tests := []struct {
		name            string
		c               *health.Case
		diagnosis       health.Diagnosis
		expectedChanged bool
		expectedErr     error
	}{
		{name: "a closed case", c: fixtures.CaseBuilder{ClosedOn: new("2026-12-02")}.Build(), diagnosis: confirmed, expectedErr: health.ErrCaseClosed},
		{name: "no diagnosis", c: fixtures.CaseBuilder{}.Build(), expectedErr: health.ErrInvalidKind},
		{name: "the same diagnosis", c: fixtures.CaseBuilder{}.Build(), diagnosis: suspected()},
		{name: "a new diagnosis", c: fixtures.CaseBuilder{}.Build(), diagnosis: confirmed, expectedChanged: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Diagnose method is called,
		then it returns whether it changed`, func(t *testing.T) {
			t.Parallel()

			changed, err := tt.c.Diagnose(tt.diagnosis, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedChanged, changed)
			require.Equal(t, tt.diagnosis, tt.c.Diagnosis())
		})
	}
}

func TestCase_Close(t *testing.T) {
	t.Parallel()
	lessons := must(health.ParseText("Duaxo twice worked.", health.MaxLessonsLength, health.ErrInvalidLessons))
	twoTrees := func() *health.Case {
		return fixtures.CaseBuilder{Trees: &[]health.CaseTree{{TreeID: pine}, {TreeID: maple}}}.Build()
	}
	tests := []struct {
		name        string
		c           *health.Case
		closedOn    string
		results     map[uuid.UUID]health.Result
		expectedErr error
	}{
		{name: "a closed case", c: fixtures.CaseBuilder{ClosedOn: new("2026-12-01")}.Build(), closedOn: "2026-12-02", expectedErr: health.ErrCaseClosed},
		{name: "a date before it was noticed", c: twoTrees(), closedOn: "2026-11-27", expectedErr: health.ErrInvalidClosedOn},
		{name: "a date in the future", c: twoTrees(), closedOn: "2026-12-04", expectedErr: health.ErrInvalidClosedOn},
		{name: "a missing result", c: twoTrees(), closedOn: "2026-12-02", results: map[uuid.UUID]health.Result{pine: health.Cured}, expectedErr: health.ErrMissingResult},
		{
			name: "an unknown result", c: twoTrees(), closedOn: "2026-12-02",
			results: map[uuid.UUID]health.Result{pine: health.Cured, maple: "gone"}, expectedErr: health.ErrInvalidResult,
		},
		{name: "a result for every tree", c: twoTrees(), closedOn: "2026-12-03", results: map[uuid.UUID]health.Result{pine: health.Cured, maple: health.Lost}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Close method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			err := tt.c.Close(date(tt.closedOn), tt.results, lessons, today, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.False(t, tt.c.IsOpen())
			data := tt.c.Data()
			require.Equal(t, []health.CaseTree{{TreeID: pine, Result: health.Cured}, {TreeID: maple, Result: health.Lost}}, data.Trees)
			require.Equal(t, date(tt.closedOn), data.ClosedOn)
			require.Equal(t, lessons, data.Lessons)
		})
	}

	t.Run(`Given an invalid result,
	when Close method is called,
	then the case keeps no result`, func(t *testing.T) {
		t.Parallel()
		c := twoTrees()

		require.Error(t, c.Close(date("2026-12-02"), map[uuid.UUID]health.Result{pine: health.Cured, maple: "gone"}, lessons, today, now))
		require.Equal(t, []health.CaseTree{{TreeID: pine}, {TreeID: maple}}, c.Data().Trees)
	})
}

func TestCase_Reopen(t *testing.T) {
	t.Parallel()
	t.Run(`Given a closed case,
	when Reopen method is called,
	then it is open again without results`, func(t *testing.T) {
		t.Parallel()
		c := fixtures.CaseBuilder{Trees: &[]health.CaseTree{{TreeID: pine, Result: health.Cured}}, ClosedOn: new("2026-12-02")}.Build()

		require.NoError(t, c.Reopen(now))
		require.True(t, c.IsOpen())
		require.Equal(t, []health.CaseTree{{TreeID: pine}}, c.Data().Trees)
	})

	t.Run(`Given an open case,
	when Reopen method is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, fixtures.CaseBuilder{}.Build().Reopen(now), health.ErrCaseOpen)
	})
}
