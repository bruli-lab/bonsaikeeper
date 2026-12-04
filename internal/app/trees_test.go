package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	nejikanID      = uuid.MustParse("3a7b9c1d-2e4f-4a6b-8c0d-1e2f3a4b5c6d")
	validTreeInput = app.TreeInput{
		Name: " Magraner  del balcó ", SpeciesID: nejikanID, AcquiredOn: "2024-03-15", Source: "nursery", Status: "active", Notes: "Prebonsai.",
	}
)

func withTreeInput(change func(in *app.TreeInput)) app.TreeInput {
	in := validTreeInput
	change(&in)
	return in
}

type treeDeps struct {
	users   *UserRepositoryMock
	species *SpeciesRepositoryMock
	trees   *TreeRepositoryMock
}

type treeErrs struct {
	user, species, find, write error
	tree                       func() *tree.Tree
}

func newTreeDeps(errs *treeErrs) treeDeps {
	return treeDeps{
		users: usersWithRole(user.RoleMember, errs.user),
		species: &SpeciesRepositoryMock{
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*species.Species, error) {
				if errs.species != nil {
					return nil, errs.species
				}
				return fixtures.SpeciesBuilder{ID: &id}.Build(), nil
			},
		},
		trees: &TreeRepositoryMock{
			FindByIDFunc: func(context.Context, uuid.UUID) (*tree.Tree, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				return errs.tree(), nil
			},
			AddFunc:         func(context.Context, *tree.Tree) error { return errs.write },
			UpdateFunc:      func(context.Context, *tree.Tree) error { return errs.write },
			MarkDeletedFunc: func(context.Context, *tree.Tree) error { return errs.write },
			RecoverFunc:     func(context.Context, *tree.Tree) error { return errs.write },
			DeleteFunc:      func(context.Context, uuid.UUID) error { return errs.write },
		},
	}
}

func requireTreeSaved(t *testing.T, saved *tree.Tree, ownerID uuid.UUID) {
	t.Helper()
	d := saved.Details()
	require.Equal(t, ownerID, saved.OwnerID())
	require.Equal(t, "Magraner del balcó", d.Name.String())
	require.Equal(t, nejikanID, d.SpeciesID)
	require.Equal(t, "2024-03-15", d.AcquiredOn.String())
	require.Equal(t, tree.Nursery, d.Source)
	require.Equal(t, tree.Active, d.Status)
	require.Equal(t, "Prebonsai.", d.Notes.String())
}

func TestCreateTree_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        treeErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "no name", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.Name = " " })}, expectedErr: tree.ErrInvalidName},
		{name: "no species", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.SpeciesID = uuid.Nil })}, expectedErr: tree.ErrInvalidSpecies},
		{name: "an unknown status", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.Status = "lost" })}, expectedErr: tree.ErrInvalidStatus},
		{name: "an unknown source", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.Source = "market" })}, expectedErr: tree.ErrInvalidSource},
		{name: "a wrong date", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.AcquiredOn = "2024-13-01" })}, expectedErr: tree.ErrInvalidAcquiredOn},
		{
			name: "a date after today in the owner timezone", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.AcquiredOn = "2026-12-02" })},
			expectedErr: tree.ErrInvalidAcquiredOn,
		},
		{
			name: "long notes", cmd: app.CreateTreeCmd{Input: withTreeInput(func(in *app.TreeInput) { in.Notes = string(make([]byte, 2001)) })},
			expectedErr: tree.ErrInvalidNotes,
		},
		{name: "an unknown species", cmd: app.CreateTreeCmd{Input: validTreeInput}, errs: treeErrs{species: species.ErrNotFound}, expectedErr: tree.ErrInvalidSpecies},
		{name: "a failing species lookup", cmd: app.CreateTreeCmd{Input: validTreeInput}, errs: treeErrs{species: errTest}, expectedErr: errTest},
		{name: "an unknown owner", cmd: app.CreateTreeCmd{Input: validTreeInput}, errs: treeErrs{user: user.ErrNotFound}, expectedErr: user.ErrNotFound},
		{name: "a failing write", cmd: app.CreateTreeCmd{Input: validTreeInput}, errs: treeErrs{write: errTest}, expectedErr: errTest},
		{name: "valid data", cmd: app.CreateTreeCmd{Input: validTreeInput}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			ownerID, id := uuid.New(), uuid.New()
			cmd := tt.cmd
			if c, ok := cmd.(app.CreateTreeCmd); ok {
				c.ID, c.OwnerID, c.At = id, ownerID, now
				cmd = c
			}
			deps := newTreeDeps(&tt.errs)

			_, err := app.NewCreateTree(deps.users, deps.species, deps.trees, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.errs.write == nil {
					require.Empty(t, deps.trees.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			added := deps.trees.AddCalls()[0].T
			require.Equal(t, id, added.ID())
			requireTreeSaved(t, added, ownerID)
			require.True(t, now.Equal(added.CreatedAt()))
		})
	}

	t.Run(`Given a tree acquired today when it is already tomorrow in UTC+1,
	when Handle method is called,
	then the date is accepted`, func(t *testing.T) {
		t.Parallel()
		deps := newTreeDeps(&treeErrs{})
		cmd := app.CreateTreeCmd{
			ID: uuid.New(), OwnerID: uuid.New(), At: time.Date(2026, time.November, 30, 23, 30, 0, 0, time.UTC),
			Input: withTreeInput(func(in *app.TreeInput) { in.AcquiredOn = "2026-12-01" }),
		}

		_, err := app.NewCreateTree(deps.users, deps.species, deps.trees, tracer()).Handle(t.Context(), cmd)

		require.NoError(t, err)
	})
}

func treeEditCases(ownerID uuid.UUID) []struct {
	name        string
	errs        treeErrs
	expectedErr error
} {
	other := uuid.New()
	own := func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &ownerID}.Build() }
	foreign := func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &other}.Build() }
	deleted := func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &ownerID, DeletedAt: new(now)}.Build() }
	return []struct {
		name        string
		errs        treeErrs
		expectedErr error
	}{
		{name: "an unknown tree", errs: treeErrs{find: tree.ErrNotFound, tree: own}, expectedErr: tree.ErrNotFound},
		{name: "a tree of another user", errs: treeErrs{tree: foreign}, expectedErr: tree.ErrNotFound},
		{name: "a deleted tree", errs: treeErrs{tree: deleted}, expectedErr: tree.ErrNotFound},
		{name: "a failing write", errs: treeErrs{tree: own, write: errTest}, expectedErr: errTest},
		{name: "an own tree", errs: treeErrs{tree: own}},
	}
}

func TestUpdateTree_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	later := now.Add(time.Hour)
	for _, tt := range treeEditCases(ownerID) {
		t.Run(`Given `+tt.name+`,
		when the tree is updated,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTreeDeps(&tt.errs)
			cmd := app.UpdateTreeCmd{ID: uuid.New(), OwnerID: ownerID, Input: validTreeInput, At: later}

			_, err := app.NewUpdateTree(deps.users, deps.species, deps.trees, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			updated := deps.trees.UpdateCalls()[0].T
			requireTreeSaved(t, updated, ownerID)
			require.True(t, later.Equal(updated.UpdatedAt()))
		})
	}

	t.Run(`Given invalid details,
	when the tree is updated,
	then it returns the validation error and writes nothing`, func(t *testing.T) {
		t.Parallel()
		deps := newTreeDeps(&treeErrs{tree: func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &ownerID}.Build() }})
		cmd := app.UpdateTreeCmd{ID: uuid.New(), OwnerID: ownerID, Input: withTreeInput(func(in *app.TreeInput) { in.Status = "" }), At: later}

		_, err := app.NewUpdateTree(deps.users, deps.species, deps.trees, tracer()).Handle(t.Context(), cmd)

		require.ErrorIs(t, err, tree.ErrInvalidStatus)
		require.Empty(t, deps.trees.UpdateCalls())
	})

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()
		deps := newTreeDeps(&treeErrs{})

		_, err := app.NewUpdateTree(deps.users, deps.species, deps.trees, tracer()).Handle(t.Context(), otherCmd{})

		require.IsType(t, cqs.InvalidCommandError{}, err)
	})
}

func TestDeleteTree_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	for _, tt := range treeEditCases(ownerID) {
		t.Run(`Given `+tt.name+`,
		when the tree is deleted,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTreeDeps(&tt.errs)
			later := now.Add(time.Hour)

			_, err := app.NewDeleteTree(deps.trees, tracer()).Handle(t.Context(), app.DeleteTreeCmd{ID: uuid.New(), OwnerID: ownerID, At: later})

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			deleted := deps.trees.MarkDeletedCalls()[0].T
			require.True(t, deleted.Deleted())
			require.Equal(t, later, deleted.DeletedAt())
			require.False(t, deleted.IsActive())
		})
	}

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewDeleteTree(&TreeRepositoryMock{}, tracer()).Handle(t.Context(), otherCmd{})

		require.IsType(t, cqs.InvalidCommandError{}, err)
	})
}

func TestListTrees_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	pineID := uuid.New()
	pine := fixtures.SpeciesBuilder{ID: &pineID, ScientificName: new("Pinus sylvestris"), Catalan: new("Pi roig"), English: new("Scots pine")}.Build()
	nejikan := fixtures.SpeciesBuilder{}.Build()
	trees := []*tree.Tree{
		fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &ownerID, Name: new("Om"), SpeciesID: new(uuid.New())}.Build(),
		fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &ownerID, Name: new("Àlber"), SpeciesID: &pineID, Status: new(tree.Dead)}.Build(),
		fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &ownerID, Name: new("Bosc"), AcquiredOn: new("")}.Build(),
		fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &ownerID, Name: new("Esborrat"), DeletedAt: new(now)}.Build(),
	}
	tests := []struct {
		name          string
		query         cqs.Query
		findErr       error
		expectedErr   error
		expectedNames []string
		expectedSpp   []string
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing repository", query: app.ListTreesQuery{OwnerID: ownerID, Locale: "ca"}, findErr: errTest, expectedErr: errTest},
		{
			name: "the trees of the owner in Catalan", query: app.ListTreesQuery{OwnerID: ownerID, Locale: "ca"},
			expectedNames: []string{"Àlber", "Bosc", "Om"}, expectedSpp: []string{"Pi roig", "Magraner 'Nejikan'", ""},
		},
		{
			name: "the trees of the owner in English", query: app.ListTreesQuery{OwnerID: ownerID, Locale: "en"},
			expectedNames: []string{"Àlber", "Bosc", "Om"}, expectedSpp: []string{"Scots pine", "Pomegranate 'Nejikan'", ""},
		},
		{
			name: "the deleted trees of the owner", query: app.ListTreesQuery{OwnerID: ownerID, Locale: "ca", Deleted: true},
			expectedNames: []string{"Esborrat"}, expectedSpp: []string{"Magraner 'Nejikan'"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &TreeRepositoryMock{FindByOwnerFunc: func(_ context.Context, id uuid.UUID) ([]*tree.Tree, error) {
				require.Equal(t, ownerID, id)
				return trees, tt.findErr
			}}
			spp := &SpeciesRepositoryMock{FindAllFunc: func(context.Context) ([]*species.Species, error) {
				return []*species.Species{pine, nejikan}, nil
			}}

			coverID := uuid.New()
			photos := photosWith()
			photos.CoversFunc = func(context.Context, uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
				return map[uuid.UUID]uuid.UUID{trees[1].ID(): coverID}, nil
			}

			result, err := app.NewListTrees(spp, repo, photos, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.TreeView)
			require.True(t, ok)
			names, spNames := make([]string, 0, len(views)), make([]string, 0, len(views))
			for i := range views {
				names = append(names, views[i].Name)
				spNames = append(spNames, views[i].Species)
			}
			require.Equal(t, tt.expectedNames, names)
			require.Equal(t, tt.expectedSpp, spNames)
			if len(views) == 1 {
				require.Equal(t, now, views[0].DeletedAt)
				return
			}
			require.Equal(t, "dead", views[0].Status)
			require.Equal(t, "Pinus sylvestris", views[0].ScientificName)
			require.Empty(t, views[1].AcquiredOn)
			require.Equal(t, coverID, views[0].CoverID)
			require.Equal(t, uuid.Nil, views[1].CoverID)
		})
	}
}

func TestFindTree_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	tests := []struct {
		name        string
		query       cqs.Query
		errs        treeErrs
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a tree of another user", query: app.FindTreeQuery{ID: uuid.New(), OwnerID: uuid.New(), Locale: "ca"}, expectedErr: tree.ErrNotFound},
		{name: "a failing species lookup", query: app.FindTreeQuery{ID: uuid.New(), OwnerID: ownerID, Locale: "ca"}, errs: treeErrs{species: errTest}, expectedErr: errTest},
		{name: "an own tree", query: app.FindTreeQuery{ID: uuid.New(), OwnerID: ownerID, Locale: "en"}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			errs := tt.errs
			errs.tree = func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &ownerID}.Build() }
			deps := newTreeDeps(&errs)

			coverID := uuid.New()
			photos := photosWith()
			photos.CoversFunc = func(context.Context, uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
				return map[uuid.UUID]uuid.UUID{uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a"): coverID}, nil
			}

			result, err := app.NewFindTree(deps.species, deps.trees, photos, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := result.(app.TreeView)
			require.True(t, ok)
			require.Equal(t, app.TreeView{
				ID: uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a"), Name: "Magraner del balcó", SpeciesID: nejikanID,
				Species: "Pomegranate 'Nejikan'", ScientificName: "Punica granatum 'Nejikan'", AcquiredOn: "2024-03-15",
				Source: "nursery", Status: "active", Notes: "Bought as prebonsai.", CoverID: coverID,
			}, view)
		})
	}
}

func deletedTreeCases(ownerID uuid.UUID) []struct {
	name        string
	errs        treeErrs
	expectedErr error
} {
	other := uuid.New()
	deleted := func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &ownerID, DeletedAt: new(now)}.Build() }
	return []struct {
		name        string
		errs        treeErrs
		expectedErr error
	}{
		{name: "an unknown tree", errs: treeErrs{find: tree.ErrNotFound, tree: deleted}, expectedErr: tree.ErrNotFound},
		{name: "a deleted tree of another user", errs: treeErrs{tree: func() *tree.Tree {
			return fixtures.TreeBuilder{OwnerID: &other, DeletedAt: new(now)}.Build()
		}}, expectedErr: tree.ErrNotFound},
		{name: "a tree that is not deleted", errs: treeErrs{tree: func() *tree.Tree { return fixtures.TreeBuilder{OwnerID: &ownerID}.Build() }}, expectedErr: tree.ErrNotFound},
		{name: "a failing write", errs: treeErrs{tree: deleted, write: errTest}, expectedErr: errTest},
		{name: "an own deleted tree", errs: treeErrs{tree: deleted}},
	}
}

func TestRecoverTree_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	for _, tt := range deletedTreeCases(ownerID) {
		t.Run(`Given `+tt.name+`,
		when the tree is recovered,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTreeDeps(&tt.errs)
			later := now.Add(time.Hour)

			_, err := app.NewRecoverTree(deps.trees, tracer()).Handle(t.Context(), app.RecoverTreeCmd{ID: uuid.New(), OwnerID: ownerID, At: later})

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			recovered := deps.trees.RecoverCalls()[0].T
			require.False(t, recovered.Deleted())
			require.True(t, recovered.IsActive())
			require.Equal(t, later, recovered.UpdatedAt())
		})
	}

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewRecoverTree(&TreeRepositoryMock{}, tracer()).Handle(t.Context(), otherCmd{})

		require.IsType(t, cqs.InvalidCommandError{}, err)
	})
}

func TestPurgeTree_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	for _, tt := range deletedTreeCases(ownerID) {
		t.Run(`Given `+tt.name+`,
		when the tree is deleted for good,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTreeDeps(&tt.errs)
			id, photoID := uuid.New(), uuid.New()
			photos := photosWith(fixtures.PhotoBuilder{ID: &photoID, TreeID: &id}.Build())
			storage := storageWith(errTest)

			_, err := app.NewPurgeTree(deps.trees, photos, storage, tracer()).Handle(t.Context(), app.PurgeTreeCmd{ID: id, OwnerID: ownerID})

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Empty(t, storage.DeleteCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, id, deps.trees.DeleteCalls()[0].ID)
			require.Equal(t, photoID, storage.DeleteCalls()[0].ID)
		})
	}

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewPurgeTree(&TreeRepositoryMock{}, photosWith(), storageWith(nil), tracer()).Handle(t.Context(), otherCmd{})

		require.IsType(t, cqs.InvalidCommandError{}, err)
	})
}
