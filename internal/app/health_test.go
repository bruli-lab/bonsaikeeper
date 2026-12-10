package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	mildewID     = fixtures.DefaultProblemID
	thripsID     = uuid.MustParse("a0a0a0a0-0000-4000-8000-000000000001")
	strangerProb = uuid.MustParse("a0a0a0a0-0000-4000-8000-000000000002")
	caseID       = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000001")
	noteID       = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000002")
	validProblem = app.ProblemInput{
		Catalan: " Trips ", English: "Thrips", Kind: "pest", SignsCatalan: "Silver leaves.", SignsEnglish: "Silver leaves.",
		AdviceCatalan: "Soap.", AdviceEnglish: "Soap.",
	}
	validCase = app.CaseInput{
		TreeIDs: []uuid.UUID{bigJuniper, balconyOlive}, NoticedOn: "2026-11-30", Symptoms: " Yellow needles. ", Parts: []string{"needles"},
		Diagnosis: app.DiagnosisInput{Kind: "unknown", Certainty: "suspected"},
	}
)

func healthProblems() []*health.Problem {
	stranger := uuid.New()
	return []*health.Problem{
		fixtures.ProblemBuilder{}.Build(),
		fixtures.ProblemBuilder{ID: &thripsID, OwnerID: &careOwnerID, Catalan: new("Trips"), English: new("Thrips"), Kind: new(health.Pest)}.Build(),
		fixtures.ProblemBuilder{ID: &strangerProb, OwnerID: &stranger, Catalan: new("Secret"), English: new("Secret")}.Build(),
	}
}

type healthErrs struct {
	user, problems, write, trees, observations, photos error
	stored                                             *health.Case
	observation                                        *health.Observation
}

type healthDeps struct {
	users    *UserRepositoryMock
	problems *ProblemRepositoryMock
	trees    *TreeRepositoryMock
	species  *SpeciesRepositoryMock
	cases    *CaseRepositoryMock
	photos   *PhotoRepositoryMock
}

func storedCase() *health.Case {
	return fixtures.CaseBuilder{
		ID: &caseID, OwnerID: &careOwnerID, Trees: &[]health.CaseTree{{TreeID: bigJuniper}, {TreeID: balconyOlive}},
	}.Build()
}

func newHealthDeps(errs *healthErrs) healthDeps {
	stored := errs.stored
	if stored == nil {
		stored = storedCase()
	}
	observation := errs.observation
	if observation == nil {
		observation = health.RestoreObservation(&health.ObservationData{ID: noteID, CaseID: caseID, On: stored.NoticedOn(), Trend: health.Same})
	}
	return healthDeps{
		users: usersWithRole(user.RoleMember, errs.user),
		problems: &ProblemRepositoryMock{
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*health.Problem, error) {
				if errs.problems != nil {
					return nil, errs.problems
				}
				for _, p := range healthProblems() {
					if p.ID() == id {
						return p, nil
					}
				}
				return nil, health.ErrProblemNotFound
			},
			FindVisibleFunc: func(_ context.Context, _ uuid.UUID) ([]*health.Problem, error) {
				if errs.problems != nil {
					return nil, errs.problems
				}
				return healthProblems(), nil
			},
			AddFunc:    func(context.Context, *health.Problem) error { return errs.write },
			UpdateFunc: func(context.Context, *health.Problem) error { return errs.write },
			DeleteFunc: func(context.Context, uuid.UUID) error { return errs.write },
		},
		trees: &TreeRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*tree.Tree, error) {
			if errs.trees != nil {
				return nil, errs.trees
			}
			return careTrees(), nil
		}},
		species: &SpeciesRepositoryMock{FindAllFunc: func(context.Context) ([]*species.Species, error) { return careSpecies(), nil }},
		cases: &CaseRepositoryMock{
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*health.Case, error) {
				if id != stored.ID() {
					return nil, health.ErrCaseNotFound
				}
				return health.RestoreCase(new(stored.Data())), nil
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID, uuid.UUID) ([]*health.Case, error) {
				return []*health.Case{stored, fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: new(uuid.New())}.Build()}, errs.write
			},
			AddFunc:    func(context.Context, *health.Case) error { return errs.write },
			UpdateFunc: func(context.Context, *health.Case, *health.Observation) error { return errs.write },
			DeleteFunc: func(context.Context, uuid.UUID) error { return errs.write },
			FindObservationsFunc: func(context.Context, uuid.UUID) ([]*health.Observation, error) {
				return []*health.Observation{observation}, errs.observations
			},
			FindObservationFunc: func(_ context.Context, id uuid.UUID) (*health.Observation, error) {
				if id != observation.ID() {
					return nil, health.ErrObservationNotFound
				}
				return observation, nil
			},
			AddObservationFunc:    func(context.Context, *health.Observation) error { return errs.write },
			DeleteObservationFunc: func(context.Context, uuid.UUID) error { return errs.write },
		},
		photos: &PhotoRepositoryMock{FindByCaseFunc: func(context.Context, uuid.UUID) ([]*photo.Photo, error) {
			return []*photo.Photo{fixtures.PhotoBuilder{TreeID: &bigJuniper, CaseID: &caseID}.Build()}, errs.photos
		}},
	}
}

func TestCreateProblem_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		role        user.Role
		errs        healthErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a member adding to the catalogue", cmd: app.CreateProblemCmd{Catalog: true, Input: validProblem}, role: user.RoleMember, expectedErr: user.ErrForbidden},
		{name: "no name", cmd: app.CreateProblemCmd{Input: app.ProblemInput{English: "x", Kind: "pest"}}, expectedErr: health.ErrInvalidProblemName},
		{name: "no English name", cmd: app.CreateProblemCmd{Input: app.ProblemInput{Catalan: "x", Kind: "pest"}}, expectedErr: health.ErrInvalidProblemName},
		{name: "an unknown kind", cmd: app.CreateProblemCmd{Input: app.ProblemInput{Catalan: "x", English: "x", Kind: "unknown"}}, expectedErr: health.ErrInvalidKind},
		{name: "a wrong kind", cmd: app.CreateProblemCmd{Input: app.ProblemInput{Catalan: "x", English: "x", Kind: "virus"}}, expectedErr: health.ErrInvalidKind},
		{name: "control characters in the signs", cmd: app.CreateProblemCmd{Input: withSigns("a\x00")}, expectedErr: health.ErrInvalidSigns},
		{name: "a failing repository", cmd: app.CreateProblemCmd{Input: validProblem}, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "a private problem", cmd: app.CreateProblemCmd{Input: validProblem}, role: user.RoleMember},
		{name: "a catalogue problem by an admin", cmd: app.CreateProblemCmd{Catalog: true, Input: validProblem}, role: user.RoleAdmin},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			role := tt.role
			if role == "" {
				role = user.RoleMember
			}
			cmd := tt.cmd
			if c, ok := cmd.(app.CreateProblemCmd); ok {
				c.ID, c.ActorID, c.At = thripsID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewCreateProblem(usersWithRole(role, nil), deps.problems, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := deps.problems.AddCalls()[0].P
			require.Equal(t, "Trips", saved.Details().Names.Catalan.String())
			require.Equal(t, health.Pest, saved.Details().Kind)
			require.Equal(t, role == user.RoleAdmin, saved.IsCatalog())
		})
	}
}

func withSigns(signs string) app.ProblemInput {
	in := validProblem
	in.SignsCatalan = signs
	return in
}

func TestUpdateAndDeleteProblem_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		id          uuid.UUID
		role        user.Role
		input       app.ProblemInput
		errs        healthErrs
		expectedErr error
	}{
		{name: "a problem of another user", id: strangerProb, role: user.RoleAdmin, input: validProblem, expectedErr: health.ErrProblemNotFound},
		{name: "a catalogue problem by a member", id: mildewID, role: user.RoleMember, input: validProblem, expectedErr: user.ErrForbidden},
		{name: "an unknown problem", id: uuid.New(), role: user.RoleMember, input: validProblem, expectedErr: health.ErrProblemNotFound},
		{name: "a failing repository", id: thripsID, role: user.RoleMember, input: validProblem, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "a private problem", id: thripsID, role: user.RoleMember, input: validProblem},
		{name: "a catalogue problem by an admin", id: mildewID, role: user.RoleAdmin, input: validProblem},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the update and delete Handle methods are called,
		then they return the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			users := usersWithRole(tt.role, nil)

			_, updateErr := app.NewUpdateProblem(users, deps.problems, tracer()).
				Handle(t.Context(), app.UpdateProblemCmd{ID: tt.id, ActorID: careOwnerID, Input: tt.input, At: now})
			_, deleteErr := app.NewDeleteProblem(users, deps.problems, tracer()).Handle(t.Context(), app.DeleteProblemCmd{ID: tt.id, ActorID: careOwnerID})

			if tt.expectedErr != nil {
				require.ErrorIs(t, updateErr, tt.expectedErr)
				require.ErrorIs(t, deleteErr, tt.expectedErr)
				return
			}
			require.NoError(t, updateErr)
			require.NoError(t, deleteErr)
			require.Equal(t, "Trips", deps.problems.UpdateCalls()[0].P.Details().Names.Catalan.String())
			require.Equal(t, tt.id, deps.problems.DeleteCalls()[0].ID)
		})
	}

	t.Run(`Given invalid input,
	when the update Handle method is called,
	then it returns the error without saving`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		_, err := app.NewUpdateProblem(deps.users, deps.problems, tracer()).
			Handle(t.Context(), app.UpdateProblemCmd{ID: thripsID, ActorID: careOwnerID, Input: app.ProblemInput{Kind: "pest"}, At: now})

		require.ErrorIs(t, err, health.ErrInvalidProblemName)
		require.Empty(t, deps.problems.UpdateCalls())
	})

	t.Run(`Given invalid commands,
	when the Handle methods are called,
	then they return an invalid command error`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		_, updateErr := app.NewUpdateProblem(deps.users, deps.problems, tracer()).Handle(t.Context(), otherCmd{})
		_, deleteErr := app.NewDeleteProblem(deps.users, deps.problems, tracer()).Handle(t.Context(), otherCmd{})

		require.IsType(t, cqs.InvalidCommandError{}, updateErr)
		require.IsType(t, cqs.InvalidCommandError{}, deleteErr)
	})
}

func TestListAndFindProblems_Handle(t *testing.T) {
	t.Parallel()
	t.Run(`Given catalogue, own and foreign problems,
	when ListProblems is handled in English,
	then it returns the visible ones sorted by their English name`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		result, err := app.NewListProblems(deps.users, deps.problems, tracer()).Handle(t.Context(), app.ListProblemsQuery{UserID: careOwnerID, Locale: "en"})

		require.NoError(t, err)
		views, ok := result.([]app.ProblemView)
		require.True(t, ok)
		require.Len(t, views, 2)
		require.Equal(t, "Powdery mildew", views[0].Name)
		require.True(t, views[0].Catalog)
		require.False(t, views[0].Editable)
		require.Equal(t, "Thrips", views[1].Name)
		require.True(t, views[1].Editable)
		require.Equal(t, "pest", views[1].Kind)
	})

	t.Run(`Given a catalogue problem,
	when FindProblem is handled in Catalan,
	then it returns its Catalan texts`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		result, err := app.NewFindProblem(deps.users, deps.problems, tracer()).
			Handle(t.Context(), app.FindProblemQuery{ID: mildewID, UserID: careOwnerID, Locale: "ca"})

		require.NoError(t, err)
		view, ok := result.(app.ProblemView)
		require.True(t, ok)
		require.Equal(t, "Oïdi", view.Name)
		require.Equal(t, "White powder on the leaves.", view.Signs)
		require.Equal(t, "Sulphur or Duaxo.", view.Advice)
	})

	tests := []struct {
		name        string
		query       cqs.Query
		errs        healthErrs
		expectedErr error
	}{
		{name: "an invalid list query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListProblemsQuery{UserID: careOwnerID}, errs: healthErrs{problems: errTest}, expectedErr: errTest},
		{name: "a failing user for the list", query: app.ListProblemsQuery{UserID: careOwnerID}, errs: healthErrs{user: errTest}, expectedErr: errTest},
		{name: "a foreign problem", query: app.FindProblemQuery{ID: strangerProb, UserID: careOwnerID}, expectedErr: health.ErrProblemNotFound},
		{name: "a failing user for the problem", query: app.FindProblemQuery{ID: mildewID, UserID: careOwnerID}, errs: healthErrs{user: errTest}, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is handled,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			var err error
			if _, ok := tt.query.(app.FindProblemQuery); ok {
				_, err = app.NewFindProblem(deps.users, deps.problems, tracer()).Handle(t.Context(), tt.query)
			} else {
				_, err = app.NewListProblems(deps.users, deps.problems, tracer()).Handle(t.Context(), tt.query)
			}

			requireError(t, tt.expectedErr, err)
		})
	}

	t.Run(`Given an invalid query,
	when FindProblem is handled,
	then it returns an invalid query error`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		_, err := app.NewFindProblem(deps.users, deps.problems, tracer()).Handle(t.Context(), otherQuery{})

		require.IsType(t, cqs.InvalidQueryError{}, err)
	})
}

func withCase(change func(in *app.CaseInput)) app.CaseInput {
	in := validCase
	change(&in)
	return in
}

func TestOpenCase_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		cmd               cqs.Command
		errs              healthErrs
		expectedErr       error
		expectedDiagnosis health.Diagnosis
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a wrong date", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.NoticedOn = "30/11" })}, expectedErr: health.ErrInvalidNoticedOn},
		{name: "a date in the future", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.NoticedOn = "2026-12-02" })}, expectedErr: health.ErrInvalidNoticedOn},
		{name: "an unknown part", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.Parts = []string{"fruit"} })}, expectedErr: health.ErrInvalidParts},
		{
			name: "symptoms with control characters", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.Symptoms = "a\x00" })},
			expectedErr: health.ErrInvalidSymptoms,
		},
		{name: "a wrong kind", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.Diagnosis.Kind = "virus" })}, expectedErr: health.ErrInvalidKind},
		{name: "a wrong certainty", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.Diagnosis.Certainty = "" })}, expectedErr: health.ErrInvalidCertainty},
		{
			name: "a foreign problem", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.Diagnosis.ProblemID = strangerProb })},
			expectedErr: health.ErrProblemNotFound,
		},
		{
			name: "a tree of another user", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.TreeIDs = []uuid.UUID{uuid.New()} })},
			expectedErr: health.ErrInvalidTrees,
		},
		{name: "no trees", cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) { in.TreeIDs = nil })}, expectedErr: health.ErrInvalidTrees},
		{name: "failing trees", cmd: app.OpenCaseCmd{Input: validCase}, errs: healthErrs{trees: errTest}, expectedErr: errTest},
		{name: "a failing user", cmd: app.OpenCaseCmd{Input: validCase}, errs: healthErrs{user: errTest}, expectedErr: errTest},
		{name: "a failing repository", cmd: app.OpenCaseCmd{Input: validCase}, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "an unknown problem", cmd: app.OpenCaseCmd{Input: validCase}, expectedDiagnosis: health.Diagnosis{Kind: health.Unknown, Certainty: health.Suspected}},
		{
			name: "a catalogue problem with another kind",
			cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) {
				in.Diagnosis = app.DiagnosisInput{Kind: "pest", ProblemID: mildewID, ProblemName: "ignored", Certainty: "confirmed"}
			})},
			expectedDiagnosis: health.Diagnosis{Kind: health.Fungus, ProblemID: mildewID, Certainty: health.Confirmed},
		},
		{
			name: "a catalogue problem without a kind",
			cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) {
				in.Diagnosis = app.DiagnosisInput{ProblemID: mildewID, Certainty: "suspected"}
			})},
			expectedDiagnosis: health.Diagnosis{Kind: health.Fungus, ProblemID: mildewID, Certainty: health.Suspected},
		},
		{
			name: "a free problem name",
			cmd: app.OpenCaseCmd{Input: withCase(func(in *app.CaseInput) {
				in.Diagnosis = app.DiagnosisInput{Kind: "abiotic", ProblemName: " Hail ", Certainty: "confirmed"}
			})},
			expectedDiagnosis: health.Diagnosis{Kind: health.Abiotic, ProblemName: "Hail", Certainty: health.Confirmed},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.OpenCaseCmd); ok {
				c.ID, c.OwnerID, c.At = caseID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewOpenCase(deps.users, deps.trees, deps.problems, deps.cases, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.errs.write == nil {
					require.Empty(t, deps.cases.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			saved := deps.cases.AddCalls()[0].C
			require.Equal(t, caseID, saved.ID())
			require.True(t, saved.OwnedBy(careOwnerID))
			require.Equal(t, []uuid.UUID{bigJuniper, balconyOlive}, saved.TreeIDs())
			require.Equal(t, "Yellow needles.", saved.Data().Details.Symptoms.String())
			require.Equal(t, tt.expectedDiagnosis, saved.Diagnosis())
		})
	}
}

func TestChangeCase_Handle(t *testing.T) {
	t.Parallel()
	closed := fixtures.CaseBuilder{
		ID: &caseID, OwnerID: &careOwnerID, ClosedOn: new("2026-11-30"), Trees: &[]health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}},
	}.Build()
	results := map[uuid.UUID]string{bigJuniper: "cured", balconyOlive: "lost"}
	newHandler := func(deps *healthDeps, cmd cqs.Command) cqs.CommandHandler {
		switch cmd.(type) {
		case app.UpdateCaseCmd:
			return app.NewUpdateCase(deps.users, deps.trees, deps.problems, deps.cases, tracer())
		case app.DiagnoseCaseCmd:
			return app.NewDiagnoseCase(deps.users, deps.problems, deps.cases, tracer())
		case app.CloseCaseCmd:
			return app.NewCloseCase(deps.users, deps.cases, tracer())
		default:
			return app.NewReopenCase(deps.users, deps.cases, tracer())
		}
	}
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        healthErrs
		expectedErr error
		check       func(t *testing.T, c *health.Case, o *health.Observation)
	}{
		{name: "an unknown case to update", cmd: app.UpdateCaseCmd{ID: uuid.New(), Input: validCase}, expectedErr: health.ErrCaseNotFound},
		{
			name: "a foreign tree", cmd: app.UpdateCaseCmd{ID: caseID, Input: withCase(func(in *app.CaseInput) { in.TreeIDs = []uuid.UUID{uuid.New()} })},
			expectedErr: health.ErrInvalidTrees,
		},
		{
			name: "a wrong date to update", cmd: app.UpdateCaseCmd{ID: caseID, Input: withCase(func(in *app.CaseInput) { in.NoticedOn = "" })},
			expectedErr: health.ErrInvalidNoticedOn,
		},
		{name: "a closed case to update", cmd: app.UpdateCaseCmd{ID: caseID, Input: validCase}, errs: healthErrs{stored: closed}, expectedErr: health.ErrCaseClosed},
		{name: "a failing user", cmd: app.UpdateCaseCmd{ID: caseID, Input: validCase}, errs: healthErrs{user: errTest}, expectedErr: errTest},
		{name: "a failing repository", cmd: app.UpdateCaseCmd{ID: caseID, Input: validCase}, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{
			name: "an update", cmd: app.UpdateCaseCmd{ID: caseID, Input: withCase(func(in *app.CaseInput) { in.TreeIDs = []uuid.UUID{smallJuniper} })},
			check: func(t *testing.T, c *health.Case, o *health.Observation) {
				t.Helper()
				require.Equal(t, []uuid.UUID{smallJuniper}, c.TreeIDs())
				require.Equal(t, "2026-11-30", c.NoticedOn().String())
				require.Equal(t, fixtures.DefaultProblemID, c.Diagnosis().ProblemID)
				require.Nil(t, o)
			},
		},
		{name: "a wrong diagnosis", cmd: app.DiagnoseCaseCmd{ID: caseID, Diagnosis: app.DiagnosisInput{Kind: "pest"}}, expectedErr: health.ErrInvalidCertainty},
		{
			name: "a diagnosis on a wrong date", cmd: app.DiagnoseCaseCmd{ID: caseID, On: "x", Diagnosis: app.DiagnosisInput{Kind: "pest", Certainty: "confirmed"}},
			expectedErr: health.ErrInvalidObservedOn,
		},
		{
			name:        "a diagnosis before the problem was noticed",
			cmd:         app.DiagnoseCaseCmd{ID: caseID, On: "2026-11-01", Diagnosis: app.DiagnosisInput{Kind: "pest", Certainty: "confirmed"}},
			expectedErr: health.ErrInvalidObservedOn,
		},
		{
			name: "the same diagnosis", cmd: app.DiagnoseCaseCmd{ID: caseID, Diagnosis: app.DiagnosisInput{Kind: "fungus", ProblemID: mildewID, Certainty: "suspected"}},
			check: func(t *testing.T, _ *health.Case, o *health.Observation) {
				t.Helper()
				require.Nil(t, o)
			},
		},
		{
			name: "a new diagnosis",
			cmd:  app.DiagnoseCaseCmd{ID: caseID, ObservationID: noteID, Diagnosis: app.DiagnosisInput{Kind: "pest", ProblemID: thripsID, Certainty: "confirmed"}},
			check: func(t *testing.T, c *health.Case, o *health.Observation) {
				t.Helper()
				expected := health.Diagnosis{Kind: health.Pest, ProblemID: thripsID, Certainty: health.Confirmed}
				require.Equal(t, expected, c.Diagnosis())
				require.Equal(t, noteID, o.ID())
				require.Equal(t, expected, o.Data().Diagnosis)
				require.Equal(t, "2026-12-01", o.Data().On.String())
			},
		},
		{
			name: "lessons with control characters", cmd: app.CloseCaseCmd{ID: caseID, ClosedOn: "2026-12-01", Results: results, Lessons: "\x00"},
			expectedErr: health.ErrInvalidLessons,
		},
		{
			name: "an unknown result", cmd: app.CloseCaseCmd{ID: caseID, ClosedOn: "2026-12-01", Results: map[uuid.UUID]string{bigJuniper: "gone"}},
			expectedErr: health.ErrInvalidResult,
		},
		{name: "a wrong closing date", cmd: app.CloseCaseCmd{ID: caseID, ClosedOn: "", Results: results}, expectedErr: health.ErrInvalidClosedOn},
		{
			name: "a missing result", cmd: app.CloseCaseCmd{ID: caseID, ClosedOn: "2026-12-01", Results: map[uuid.UUID]string{bigJuniper: "cured"}},
			expectedErr: health.ErrMissingResult,
		},
		{
			name: "a closing", cmd: app.CloseCaseCmd{ID: caseID, ClosedOn: "2026-12-01", Results: results, Lessons: " Copper. "},
			check: func(t *testing.T, c *health.Case, _ *health.Observation) {
				t.Helper()
				require.False(t, c.IsOpen())
				require.Equal(t, []health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}, {TreeID: balconyOlive, Result: health.Lost}}, c.Data().Trees)
				require.Equal(t, "Copper.", c.Data().Lessons.String())
			},
		},
		{name: "an open case to reopen", cmd: app.ReopenCaseCmd{ID: caseID}, expectedErr: health.ErrCaseOpen},
		{
			name: "a closed case to reopen", cmd: app.ReopenCaseCmd{ID: caseID}, errs: healthErrs{stored: closed},
			check: func(t *testing.T, c *health.Case, _ *health.Observation) {
				t.Helper()
				require.True(t, c.IsOpen())
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			cmd := tt.cmd
			switch c := cmd.(type) {
			case app.UpdateCaseCmd:
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			case app.DiagnoseCaseCmd:
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			case app.CloseCaseCmd:
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			case app.ReopenCaseCmd:
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}

			_, err := newHandler(&deps, cmd).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				if tt.errs.write == nil {
					require.Empty(t, deps.cases.UpdateCalls())
				}
				return
			}
			require.NoError(t, err)
			call := deps.cases.UpdateCalls()[0]
			tt.check(t, call.C, call.O)
		})
	}

	t.Run(`Given invalid commands,
	when the Handle methods are called,
	then they return an invalid command error`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})
		handlers := []cqs.CommandHandler{
			app.NewUpdateCase(deps.users, deps.trees, deps.problems, deps.cases, tracer()),
			app.NewDiagnoseCase(deps.users, deps.problems, deps.cases, tracer()),
			app.NewCloseCase(deps.users, deps.cases, tracer()),
			app.NewReopenCase(deps.users, deps.cases, tracer()),
			app.NewDeleteCase(deps.cases, tracer()),
			app.NewAddObservation(deps.users, deps.cases, tracer()),
			app.NewDeleteObservation(deps.cases, tracer()),
		}
		for _, h := range handlers {
			_, err := h.Handle(t.Context(), otherCmd{})
			require.IsType(t, cqs.InvalidCommandError{}, err)
		}
	})
}

func TestDeleteCase_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		id          uuid.UUID
		stored      *health.Case
		errs        healthErrs
		expectedErr error
	}{
		{name: "an unknown case", id: uuid.New(), expectedErr: health.ErrCaseNotFound},
		{name: "a case of another user", id: caseID, stored: fixtures.CaseBuilder{ID: &caseID, OwnerID: new(uuid.New())}.Build(), expectedErr: health.ErrCaseNotFound},
		{name: "a failing repository", id: caseID, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "an own case", id: caseID},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			errs := tt.errs
			errs.stored = tt.stored
			deps := newHealthDeps(&errs)

			_, err := app.NewDeleteCase(deps.cases, tracer()).Handle(t.Context(), app.DeleteCaseCmd{ID: tt.id, OwnerID: careOwnerID})

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, caseID, deps.cases.DeleteCalls()[0].ID)
		})
	}
}

func TestObservations_Handle(t *testing.T) {
	t.Parallel()
	closed := fixtures.CaseBuilder{
		ID: &caseID, OwnerID: &careOwnerID, ClosedOn: new("2026-11-30"), Trees: &[]health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}},
	}.Build()
	diagnosisNote := health.RestoreObservation(&health.ObservationData{
		ID: noteID, CaseID: caseID, On: storedCase().NoticedOn(), Diagnosis: health.Diagnosis{Kind: health.Pest, Certainty: health.Suspected},
	})
	foreignNote := health.RestoreObservation(&health.ObservationData{ID: noteID, CaseID: uuid.New(), Trend: health.Same})
	addTests := []struct {
		name        string
		cmd         app.AddObservationCmd
		errs        healthErrs
		expectedErr error
	}{
		{name: "a wrong trend", cmd: app.AddObservationCmd{CaseID: caseID, Trend: "ok"}, expectedErr: health.ErrInvalidTrend},
		{name: "notes with control characters", cmd: app.AddObservationCmd{CaseID: caseID, Notes: "\x00"}, expectedErr: health.ErrInvalidNotes},
		{name: "an unknown case", cmd: app.AddObservationCmd{CaseID: uuid.New(), Trend: "same"}, expectedErr: health.ErrCaseNotFound},
		{name: "a failing user", cmd: app.AddObservationCmd{CaseID: caseID, Trend: "same"}, errs: healthErrs{user: errTest}, expectedErr: errTest},
		{name: "a wrong date", cmd: app.AddObservationCmd{CaseID: caseID, Trend: "same", On: "yesterday"}, expectedErr: health.ErrInvalidObservedOn},
		{name: "nothing to say", cmd: app.AddObservationCmd{CaseID: caseID}, expectedErr: health.ErrEmptyObservation},
		{name: "a closed case", cmd: app.AddObservationCmd{CaseID: caseID, Trend: "same"}, errs: healthErrs{stored: closed}, expectedErr: health.ErrCaseClosed},
		{name: "a failing repository", cmd: app.AddObservationCmd{CaseID: caseID, Trend: "same"}, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "a follow-up", cmd: app.AddObservationCmd{CaseID: caseID, Trend: "better", Notes: " New buds. ", On: "2026-11-29"}},
	}
	for _, tt := range addTests {
		t.Run(`Given `+tt.name+`,
		when AddObservation is handled,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			cmd := tt.cmd
			cmd.ID, cmd.OwnerID, cmd.At = noteID, careOwnerID, now

			_, err := app.NewAddObservation(deps.users, deps.cases, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			saved := deps.cases.AddObservationCalls()[0].O.Data()
			require.Equal(t, noteID, saved.ID)
			require.Equal(t, health.Better, saved.Trend)
			require.Equal(t, "New buds.", saved.Notes.String())
			require.Equal(t, "2026-11-29", saved.On.String())
		})
	}

	deleteTests := []struct {
		name        string
		cmd         app.DeleteObservationCmd
		errs        healthErrs
		expectedErr error
	}{
		{name: "an unknown case", cmd: app.DeleteObservationCmd{ID: noteID, CaseID: uuid.New()}, expectedErr: health.ErrCaseNotFound},
		{name: "a closed case", cmd: app.DeleteObservationCmd{ID: noteID, CaseID: caseID}, errs: healthErrs{stored: closed}, expectedErr: health.ErrCaseClosed},
		{name: "an unknown follow-up", cmd: app.DeleteObservationCmd{ID: uuid.New(), CaseID: caseID}, expectedErr: health.ErrObservationNotFound},
		{
			name: "a follow-up of another case", cmd: app.DeleteObservationCmd{ID: noteID, CaseID: caseID}, errs: healthErrs{observation: foreignNote},
			expectedErr: health.ErrObservationNotFound,
		},
		{
			name: "a diagnosis change", cmd: app.DeleteObservationCmd{ID: noteID, CaseID: caseID}, errs: healthErrs{observation: diagnosisNote},
			expectedErr: health.ErrObservationNotFound,
		},
		{name: "a failing repository", cmd: app.DeleteObservationCmd{ID: noteID, CaseID: caseID}, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "a follow-up", cmd: app.DeleteObservationCmd{ID: noteID, CaseID: caseID}},
	}
	for _, tt := range deleteTests {
		t.Run(`Given `+tt.name+`,
		when DeleteObservation is handled,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			cmd := tt.cmd
			cmd.OwnerID = careOwnerID

			_, err := app.NewDeleteObservation(deps.cases, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, noteID, deps.cases.DeleteObservationCalls()[0].ID)
		})
	}
}

func TestListAndFindCases_Handle(t *testing.T) {
	t.Parallel()
	t.Run(`Given an own and a foreign case,
	when ListCases is handled,
	then it returns the own one with its trees, species and problem`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		result, err := app.NewListCases(deps.users, deps.species, deps.trees, deps.problems, deps.cases, tracer()).
			Handle(t.Context(), app.ListCasesQuery{OwnerID: careOwnerID, Locale: "ca", TreeID: bigJuniper, At: now})

		require.NoError(t, err)
		views, ok := result.([]app.CaseView)
		require.True(t, ok)
		require.Len(t, views, 1)
		v := views[0]
		require.Equal(t, caseID, v.ID)
		require.Equal(t, []app.CaseTreeView{
			{ID: bigJuniper, Name: "Savina gran", SpeciesID: juniperID, Species: "Savina", Active: true},
			{ID: balconyOlive, Name: "Ullastre del balcó", SpeciesID: oliveID, Species: "Ullastre", Active: true},
		}, v.Trees)
		require.Equal(t, app.DiagnosisView{Kind: "fungus", ProblemID: mildewID, Problem: "Oïdi", Certainty: "suspected"}, v.Diagnosis)
		require.Equal(t, []string{"leaves"}, v.Parts)
		require.True(t, v.Open)
		require.Equal(t, 3, v.Days)
		require.True(t, v.Includes(balconyOlive))
		require.False(t, v.Includes(blackPine))
		require.Equal(t, bigJuniper, deps.cases.FindByOwnerCalls()[0].TreeID)
	})

	t.Run(`Given a closed case,
	when FindCase is handled,
	then it returns its follow-ups, photos and days until it closed`, func(t *testing.T) {
		t.Parallel()
		closed := fixtures.CaseBuilder{
			ID: &caseID, OwnerID: &careOwnerID, ClosedOn: new("2026-11-30"), Diagnosis: &health.Diagnosis{Kind: health.Abiotic, ProblemName: "Hail", Certainty: health.Confirmed},
			Trees: &[]health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}, {TreeID: uuid.New()}},
		}.Build()
		note := health.RestoreObservation(&health.ObservationData{
			ID: noteID, CaseID: caseID, On: closed.NoticedOn(), Diagnosis: health.Diagnosis{Kind: health.Pest, ProblemID: thripsID, Certainty: health.Suspected},
		})
		deps := newHealthDeps(&healthErrs{stored: closed, observation: note})

		result, err := app.NewFindCase(deps.users, deps.species, deps.trees, deps.problems, deps.cases, deps.photos, noSuggestions(), tracer()).
			Handle(t.Context(), app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID, Locale: "en", At: now})

		require.NoError(t, err)
		v, ok := result.(app.CaseView)
		require.True(t, ok)
		require.False(t, v.Open)
		require.Equal(t, 2, v.Days)
		require.Equal(t, "Hail", v.Diagnosis.Problem)
		require.Equal(t, []app.CaseTreeView{{ID: bigJuniper, Name: "Savina gran", SpeciesID: juniperID, Species: "Juniper", Active: true, Result: "cured"}}, v.Trees)
		require.Equal(t, []app.ObservationView{{
			ID: noteID, On: "2026-11-28", Diagnosis: &app.DiagnosisView{Kind: "pest", ProblemID: thripsID, Problem: "Thrips", Certainty: "suspected"},
		}}, v.Observations)
		require.Len(t, v.Photos, 1)
		require.Equal(t, caseID, v.Photos[0].CaseID)
	})

	tests := []struct {
		name        string
		query       cqs.Query
		errs        healthErrs
		expectedErr error
	}{
		{name: "an invalid list query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListCasesQuery{OwnerID: careOwnerID}, errs: healthErrs{write: errTest}, expectedErr: errTest},
		{name: "failing names for the list", query: app.ListCasesQuery{OwnerID: careOwnerID}, errs: healthErrs{problems: errTest}, expectedErr: errTest},
		{name: "an unknown case", query: app.FindCaseQuery{ID: uuid.New(), OwnerID: careOwnerID}, expectedErr: health.ErrCaseNotFound},
		{name: "a case of another user", query: app.FindCaseQuery{ID: caseID, OwnerID: uuid.New()}, expectedErr: health.ErrCaseNotFound},
		{name: "failing names", query: app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID}, errs: healthErrs{trees: errTest}, expectedErr: errTest},
		{name: "a failing user", query: app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID}, errs: healthErrs{user: errTest}, expectedErr: errTest},
		{name: "failing follow-ups", query: app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID}, errs: healthErrs{observations: errTest}, expectedErr: errTest},
		{name: "failing photos", query: app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID}, errs: healthErrs{photos: errTest}, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is handled,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&tt.errs)
			var err error
			if _, ok := tt.query.(app.FindCaseQuery); ok {
				_, err = app.NewFindCase(deps.users, deps.species, deps.trees, deps.problems, deps.cases, deps.photos, noSuggestions(), tracer()).Handle(t.Context(), tt.query)
			} else {
				_, err = app.NewListCases(deps.users, deps.species, deps.trees, deps.problems, deps.cases, tracer()).Handle(t.Context(), tt.query)
			}

			requireError(t, tt.expectedErr, err)
		})
	}

	t.Run(`Given an invalid query,
	when FindCase is handled,
	then it returns an invalid query error`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})

		_, err := app.NewFindCase(deps.users, deps.species, deps.trees, deps.problems, deps.cases, deps.photos, noSuggestions(), tracer()).Handle(t.Context(), otherQuery{})

		require.IsType(t, cqs.InvalidQueryError{}, err)
	})
}
