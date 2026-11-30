package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var validSpeciesInput = app.SpeciesInput{
	ScientificName: "Pinus thunbergii 'Kotobuki'",
	Catalan:        "Pi negre japonès 'Kotobuki'",
	English:        "Japanese black pine 'Kotobuki'",
	Family:         "Pinaceae",
	Group:          "conifer",
	Foliage:        "evergreen",
}

func withInput(change func(in *app.SpeciesInput)) app.SpeciesInput {
	in := validSpeciesInput
	change(&in)
	return in
}

func usersWithRole(role user.Role, findErr error) *UserRepositoryMock {
	return &UserRepositoryMock{FindByIDFunc: func(_ context.Context, id uuid.UUID) (*user.User, error) {
		if findErr != nil {
			return nil, findErr
		}
		return fixtures.UserBuilder{ID: &id, Role: &role}.Build(), nil
	}}
}

type adminCase struct {
	name        string
	role        user.Role
	findUserErr error
	input       app.SpeciesInput
	repoErr     error
	expectedErr error
}

func adminCases() []adminCase {
	return []adminCase{
		{name: "a member", role: user.RoleMember, input: validSpeciesInput, expectedErr: user.ErrForbidden},
		{name: "an unknown user", role: user.RoleAdmin, findUserErr: user.ErrNotFound, input: validSpeciesInput, expectedErr: user.ErrForbidden},
		{name: "a failing user lookup", role: user.RoleAdmin, findUserErr: errTest, input: validSpeciesInput, expectedErr: errTest},
		{
			name: "an admin and no scientific name", role: user.RoleAdmin,
			input: withInput(func(in *app.SpeciesInput) { in.ScientificName = "" }), expectedErr: species.ErrInvalidScientificName,
		},
		{name: "an admin and no Catalan name", role: user.RoleAdmin, input: withInput(func(in *app.SpeciesInput) { in.Catalan = " " }), expectedErr: species.ErrInvalidName},
		{name: "an admin and no English name", role: user.RoleAdmin, input: withInput(func(in *app.SpeciesInput) { in.English = "" }), expectedErr: species.ErrInvalidName},
		{name: "an admin and no family", role: user.RoleAdmin, input: withInput(func(in *app.SpeciesInput) { in.Family = "" }), expectedErr: species.ErrInvalidFamily},
		{
			name: "an admin and an unknown group", role: user.RoleAdmin,
			input: withInput(func(in *app.SpeciesInput) { in.Group = "shrub" }), expectedErr: species.ErrInvalidGroup,
		},
		{
			name: "an admin and an unknown foliage", role: user.RoleAdmin,
			input: withInput(func(in *app.SpeciesInput) { in.Foliage = "" }), expectedErr: species.ErrInvalidFoliage,
		},
		{
			name: "an admin and a scientific name in use", role: user.RoleAdmin, input: validSpeciesInput,
			repoErr: species.ErrScientificNameInUse, expectedErr: species.ErrScientificNameInUse,
		},
		{name: "an admin and valid data", role: user.RoleAdmin, input: validSpeciesInput},
	}
}

func requireKotobuki(t *testing.T, s *species.Species) {
	t.Helper()
	d := s.Details()
	require.Equal(t, "Pinus thunbergii 'Kotobuki'", d.ScientificName.String())
	require.Equal(t, "Pi negre japonès 'Kotobuki'", d.Names.Catalan.String())
	require.Equal(t, "Japanese black pine 'Kotobuki'", d.Names.English.String())
	require.Equal(t, "Pinaceae", d.Family.String())
	require.Equal(t, species.Conifer, d.Group)
	require.Equal(t, species.Evergreen, d.Foliage)
}

func TestCreateSpecies_Handle(t *testing.T) {
	t.Parallel()
	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewCreateSpecies(usersWithRole(user.RoleAdmin, nil), &SpeciesRepositoryMock{}, tracer()).Handle(t.Context(), otherCmd{})

		requireError(t, cqs.InvalidCommandError{}, err)
	})

	for _, tt := range adminCases() {
		t.Run(`Given `+tt.name+`,
		when a species is created,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &SpeciesRepositoryMock{AddFunc: func(context.Context, *species.Species) error { return tt.repoErr }}
			cmd := app.CreateSpeciesCmd{ID: uuid.New(), ActorID: uuid.New(), Input: tt.input, At: now}

			_, err := app.NewCreateSpecies(usersWithRole(tt.role, tt.findUserErr), repo, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.repoErr == nil {
					require.Empty(t, repo.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			added := repo.AddCalls()[0].S
			require.Equal(t, cmd.ID, added.ID())
			require.Equal(t, now, added.CreatedAt())
			requireKotobuki(t, added)
		})
	}
}

func TestUpdateSpecies_Handle(t *testing.T) {
	t.Parallel()
	later := now.Add(time.Hour)
	cases := append(adminCases(), adminCase{
		name: "an admin and an unknown species", role: user.RoleAdmin, input: validSpeciesInput, repoErr: species.ErrNotFound, expectedErr: species.ErrNotFound,
	})
	for _, tt := range cases {
		t.Run(`Given `+tt.name+`,
		when a species is updated,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			existing := fixtures.SpeciesBuilder{}.Build()
			repo := &SpeciesRepositoryMock{
				FindByIDFunc: func(_ context.Context, _ uuid.UUID) (*species.Species, error) {
					if errors.Is(tt.repoErr, species.ErrNotFound) {
						return nil, tt.repoErr
					}
					return existing, nil
				},
				UpdateFunc: func(context.Context, *species.Species) error { return tt.repoErr },
			}
			cmd := app.UpdateSpeciesCmd{ID: existing.ID(), ActorID: uuid.New(), Input: tt.input, At: later}

			_, err := app.NewUpdateSpecies(usersWithRole(tt.role, tt.findUserErr), repo, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.repoErr == nil {
					require.Empty(t, repo.UpdateCalls())
				}
				return
			}
			require.NoError(t, err)
			updated := repo.UpdateCalls()[0].S
			require.Equal(t, later, updated.UpdatedAt())
			requireKotobuki(t, updated)
		})
	}

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewUpdateSpecies(usersWithRole(user.RoleAdmin, nil), &SpeciesRepositoryMock{}, tracer()).Handle(t.Context(), otherCmd{})

		requireError(t, cqs.InvalidCommandError{}, err)
	})
}

func TestDeleteSpecies_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		role        user.Role
		deleteErr   error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, role: user.RoleAdmin, expectedErr: cqs.InvalidCommandError{}},
		{name: "a member", cmd: app.DeleteSpeciesCmd{ID: uuid.New(), ActorID: uuid.New()}, role: user.RoleMember, expectedErr: user.ErrForbidden},
		{
			name: "an admin and a species in use", cmd: app.DeleteSpeciesCmd{ID: uuid.New(), ActorID: uuid.New()}, role: user.RoleAdmin,
			deleteErr: species.ErrInUse, expectedErr: species.ErrInUse,
		},
		{name: "an admin and an unused species", cmd: app.DeleteSpeciesCmd{ID: uuid.New(), ActorID: uuid.New()}, role: user.RoleAdmin},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &SpeciesRepositoryMock{DeleteFunc: func(context.Context, uuid.UUID) error { return tt.deleteErr }}

			_, err := app.NewDeleteSpecies(usersWithRole(tt.role, nil), repo, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.deleteErr == nil {
					require.Empty(t, repo.DeleteCalls())
				}
				return
			}
			require.NoError(t, err)
			cmd, _ := tt.cmd.(app.DeleteSpeciesCmd)
			require.Equal(t, cmd.ID, repo.DeleteCalls()[0].ID)
		})
	}
}

func TestSelectSpecies_Handle(t *testing.T) {
	t.Parallel()
	first, second := uuid.New(), uuid.New()
	tests := []struct {
		name        string
		cmd         cqs.Command
		replaceErr  error
		expectedIDs []uuid.UUID
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown species", cmd: app.SelectSpeciesCmd{SpeciesIDs: []uuid.UUID{first}}, replaceErr: species.ErrNotFound, expectedErr: species.ErrNotFound},
		{name: "no species", cmd: app.SelectSpeciesCmd{}, expectedIDs: []uuid.UUID{}},
		{name: "repeated species", cmd: app.SelectSpeciesCmd{SpeciesIDs: []uuid.UUID{second, first, second}}, expectedIDs: []uuid.UUID{first, second}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &SpeciesRepositoryMock{ReplaceSelectionFunc: func(context.Context, uuid.UUID, []uuid.UUID, time.Time) error { return tt.replaceErr }}

			_, err := app.NewSelectSpecies(repo, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.ElementsMatch(t, tt.expectedIDs, repo.ReplaceSelectionCalls()[0].SpeciesIDs)
			require.Len(t, repo.ReplaceSelectionCalls()[0].SpeciesIDs, len(tt.expectedIDs))
		})
	}
}

func TestListSpecies_Handle(t *testing.T) {
	t.Parallel()
	om := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("Ulmus minor"), Catalan: new("Om"), English: new("Field elm")}.Build()
	auro := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("Acer palmatum"), Catalan: new("Auró japonès"), English: new("Japanese maple")}.Build()
	alzina := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("Quercus ilex"), Catalan: new("alzina"), English: new("Holm oak")}.Build()
	all := []*species.Species{om, auro, alzina}
	tests := []struct {
		name, locale  string
		query         cqs.Query
		findErr       error
		selectedErr   error
		expectedNames []string
		expectedErr   error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing catalog", query: app.ListSpeciesQuery{Locale: "ca"}, findErr: errTest, expectedErr: errTest},
		{name: "a failing selection", query: app.ListSpeciesQuery{Locale: "ca"}, selectedErr: errTest, expectedErr: errTest},
		{name: "the Catalan locale", query: app.ListSpeciesQuery{Locale: "ca"}, expectedNames: []string{"alzina", "Auró japonès", "Om"}},
		{name: "the English locale", query: app.ListSpeciesQuery{Locale: "en"}, expectedNames: []string{"Field elm", "Holm oak", "Japanese maple"}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the catalog sorted by name with the user selection`, func(t *testing.T) {
			t.Parallel()
			userID := uuid.New()
			repo := &SpeciesRepositoryMock{
				FindAllFunc:      func(context.Context) ([]*species.Species, error) { return all, tt.findErr },
				FindSelectedFunc: func(context.Context, uuid.UUID) ([]uuid.UUID, error) { return []uuid.UUID{auro.ID()}, tt.selectedErr },
			}
			query := tt.query
			if q, ok := query.(app.ListSpeciesQuery); ok {
				q.UserID = userID
				query = q
			}

			result, err := app.NewListSpecies(repo, tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.SpeciesView)
			require.True(t, ok)
			names := make([]string, 0, len(views))
			for _, v := range views {
				names = append(names, v.Name)
				require.Equal(t, v.ID == auro.ID(), v.Selected)
			}
			require.Equal(t, tt.expectedNames, names)
			require.Equal(t, userID, repo.FindSelectedCalls()[0].UserID)
		})
	}
}

func TestFindSpecies_Handle(t *testing.T) {
	t.Parallel()
	nejikan := fixtures.SpeciesBuilder{}.Build()
	tests := []struct {
		name         string
		query        cqs.Query
		findErr      error
		expectedName string
		expectedErr  error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown species", query: app.FindSpeciesQuery{ID: uuid.New(), Locale: "ca"}, findErr: species.ErrNotFound, expectedErr: species.ErrNotFound},
		{name: "a known species", query: app.FindSpeciesQuery{ID: nejikan.ID(), Locale: "en"}, expectedName: "Pomegranate 'Nejikan'"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &SpeciesRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*species.Species, error) { return nejikan, tt.findErr }}

			result, err := app.NewFindSpecies(repo, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := result.(app.SpeciesView)
			require.True(t, ok)
			require.Equal(t, tt.expectedName, view.Name)
			require.Equal(t, "Magraner 'Nejikan'", view.Catalan)
			require.Equal(t, "Punica granatum 'Nejikan'", view.ScientificName)
			require.Equal(t, "Lythraceae", view.Family)
			require.Equal(t, "broadleaf", view.Group)
			require.Equal(t, "deciduous", view.Foliage)
		})
	}
}
