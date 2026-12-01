package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var validProductInput = app.ProductInput{
	Name: "Re-cobre", Brand: "Massó", Type: "fungicide", Composition: "Copper oxychloride",
	Description: "Contact fungicide.", Dose: "3 ml/L", Methods: []string{"watering", "spray"},
}

func withProductInput(change func(in *app.ProductInput)) app.ProductInput {
	in := validProductInput
	in.Methods = append([]string(nil), validProductInput.Methods...)
	change(&in)
	return in
}

func requireReCobre(t *testing.T, p *product.Product) {
	t.Helper()
	d := p.Details()
	require.Equal(t, "Re-cobre", d.Name.String())
	require.Equal(t, "Massó", d.Brand.String())
	require.Equal(t, product.Fungicide, d.Type)
	require.Equal(t, "Copper oxychloride", d.Composition.String())
	require.Equal(t, "Contact fungicide.", d.Description.String())
	require.Equal(t, "3 ml/L", d.Dose.String())
	require.Equal(t, []product.Method{product.Spray, product.Watering}, d.Methods)
}

func TestCreateProduct_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cmd           cqs.Command
		role          user.Role
		addErr        error
		expectedErr   error
		expectedOwner bool
	}{
		{name: "an invalid command", cmd: otherCmd{}, role: user.RoleAdmin, expectedErr: cqs.InvalidCommandError{}},
		{name: "a member and a catalog product", cmd: app.CreateProductCmd{Catalog: true, Input: validProductInput}, role: user.RoleMember, expectedErr: user.ErrForbidden},
		{
			name: "no methods", cmd: app.CreateProductCmd{Input: withProductInput(func(in *app.ProductInput) { in.Methods = nil })},
			role: user.RoleMember, expectedErr: product.ErrInvalidMethods,
		},
		{
			name: "an unknown type", cmd: app.CreateProductCmd{Input: withProductInput(func(in *app.ProductInput) { in.Type = "herbicide" })},
			role: user.RoleMember, expectedErr: product.ErrInvalidType,
		},
		{
			name: "no name", cmd: app.CreateProductCmd{Input: withProductInput(func(in *app.ProductInput) { in.Name = "" })},
			role: user.RoleMember, expectedErr: product.ErrInvalidName,
		},
		{
			name: "a repeated name", cmd: app.CreateProductCmd{Input: validProductInput}, role: user.RoleMember,
			addErr: product.ErrNameInUse, expectedErr: product.ErrNameInUse, expectedOwner: true,
		},
		{name: "a member and a private product", cmd: app.CreateProductCmd{Input: validProductInput}, role: user.RoleMember, expectedOwner: true},
		{name: "an admin and a private product", cmd: app.CreateProductCmd{Input: validProductInput}, role: user.RoleAdmin, expectedOwner: true},
		{name: "an admin and a catalog product", cmd: app.CreateProductCmd{Catalog: true, Input: validProductInput}, role: user.RoleAdmin},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			actorID := uuid.New()
			cmd := tt.cmd
			if c, ok := cmd.(app.CreateProductCmd); ok {
				c.ID, c.ActorID, c.At = uuid.New(), actorID, now
				cmd = c
			}
			repo := &ProductRepositoryMock{AddFunc: func(context.Context, *product.Product) error { return tt.addErr }}

			_, err := app.NewCreateProduct(usersWithRole(tt.role, nil), repo, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.addErr == nil {
					require.Empty(t, repo.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			added := repo.AddCalls()[0].P
			requireReCobre(t, added)
			require.Equal(t, now, added.CreatedAt())
			if tt.expectedOwner {
				require.Equal(t, actorID, added.OwnerID())
				return
			}
			require.True(t, added.IsCatalog())
		})
	}
}

type editCase struct {
	name        string
	product     func() *product.Product
	role        user.Role
	findErr     error
	writeErr    error
	expectedErr error
}

func editCases(actorID uuid.UUID) []editCase {
	other := uuid.New()
	catalog := func() *product.Product { return fixtures.ProductBuilder{}.Build() }
	own := func() *product.Product { return fixtures.ProductBuilder{OwnerID: &actorID}.Build() }
	foreign := func() *product.Product { return fixtures.ProductBuilder{OwnerID: &other}.Build() }
	return []editCase{
		{name: "an unknown product", product: catalog, role: user.RoleAdmin, findErr: product.ErrNotFound, expectedErr: product.ErrNotFound},
		{name: "a private product of another user", product: foreign, role: user.RoleAdmin, expectedErr: product.ErrNotFound},
		{name: "a catalog product and a member", product: catalog, role: user.RoleMember, expectedErr: user.ErrForbidden},
		{name: "a catalog product and an admin", product: catalog, role: user.RoleAdmin},
		{name: "an own product and a member", product: own, role: user.RoleMember},
		{name: "a failing write", product: own, role: user.RoleMember, writeErr: errTest, expectedErr: errTest},
	}
}

func TestUpdateProduct_Handle(t *testing.T) {
	t.Parallel()
	actorID := uuid.New()
	later := now.Add(time.Hour)
	cases := append(editCases(actorID), editCase{
		name: "invalid details", product: func() *product.Product { return fixtures.ProductBuilder{OwnerID: &actorID}.Build() },
		role: user.RoleMember, expectedErr: product.ErrInvalidName,
	})
	for _, tt := range cases {
		t.Run(`Given `+tt.name+`,
		when a product is updated,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := tt.product()
			repo := &ProductRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*product.Product, error) { return p, tt.findErr },
				UpdateFunc:   func(context.Context, *product.Product) error { return tt.writeErr },
			}
			input := validProductInput
			if errors.Is(tt.expectedErr, product.ErrInvalidName) {
				input = withProductInput(func(in *app.ProductInput) { in.Name = " " })
			}
			cmd := app.UpdateProductCmd{ID: p.ID(), ActorID: actorID, Input: input, At: later}

			_, err := app.NewUpdateProduct(usersWithRole(tt.role, nil), repo, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.writeErr == nil {
					require.Empty(t, repo.UpdateCalls())
				}
				return
			}
			require.NoError(t, err)
			updated := repo.UpdateCalls()[0].P
			requireReCobre(t, updated)
			require.Equal(t, later, updated.UpdatedAt())
		})
	}

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewUpdateProduct(usersWithRole(user.RoleAdmin, nil), &ProductRepositoryMock{}, tracer()).Handle(t.Context(), otherCmd{})

		requireError(t, cqs.InvalidCommandError{}, err)
	})
}

func TestDeleteProduct_Handle(t *testing.T) {
	t.Parallel()
	actorID := uuid.New()
	cases := append(editCases(actorID), editCase{
		name: "a catalog product in use", product: func() *product.Product { return fixtures.ProductBuilder{}.Build() },
		role: user.RoleAdmin, writeErr: product.ErrInUse, expectedErr: product.ErrInUse,
	})
	for _, tt := range cases {
		t.Run(`Given `+tt.name+`,
		when a product is deleted,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p := tt.product()
			repo := &ProductRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*product.Product, error) { return p, tt.findErr },
				DeleteFunc:   func(context.Context, uuid.UUID) error { return tt.writeErr },
			}
			labelID := uuid.New()
			photos := photosWith(fixtures.PhotoBuilder{ID: &labelID, ProductID: new(p.ID())}.Build())
			storage := storageWith(nil)

			_, err := app.NewDeleteProduct(usersWithRole(tt.role, nil), repo, photos, storage, tracer()).
				Handle(t.Context(), app.DeleteProductCmd{ID: p.ID(), ActorID: actorID})

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.writeErr == nil {
					require.Empty(t, repo.DeleteCalls())
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, p.ID(), repo.DeleteCalls()[0].ID)
			require.Equal(t, labelID, storage.DeleteCalls()[0].ID)
		})
	}

	t.Run(`Given an invalid command,
	when Handle method is called,
	then it returns an invalid command error`, func(t *testing.T) {
		t.Parallel()

		_, err := app.NewDeleteProduct(usersWithRole(user.RoleAdmin, nil), &ProductRepositoryMock{}, photosWith(), storageWith(nil), tracer()).Handle(t.Context(), otherCmd{})

		requireError(t, cqs.InvalidCommandError{}, err)
	})
}

func TestSelectProducts_Handle(t *testing.T) {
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
		{
			name: "a product that cannot be selected", cmd: app.SelectProductsCmd{ProductIDs: []uuid.UUID{first}},
			replaceErr: product.ErrNotFound, expectedErr: product.ErrNotFound,
		},
		{name: "repeated products", cmd: app.SelectProductsCmd{ProductIDs: []uuid.UUID{second, first, second}}, expectedIDs: []uuid.UUID{first, second}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &ProductRepositoryMock{ReplaceSelectionFunc: func(context.Context, uuid.UUID, []uuid.UUID, time.Time) error { return tt.replaceErr }}

			_, err := app.NewSelectProducts(repo, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.ElementsMatch(t, tt.expectedIDs, repo.ReplaceSelectionCalls()[0].ProductIDs)
			require.Len(t, repo.ReplaceSelectionCalls()[0].ProductIDs, len(tt.expectedIDs))
		})
	}
}

func TestListProducts_Handle(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	duaxo := fixtures.ProductBuilder{ID: new(uuid.New())}.Build()
	aliette := fixtures.ProductBuilder{ID: new(uuid.New()), Name: new("aliette"), Brand: new("Bayer")}.Build()
	own := fixtures.ProductBuilder{ID: new(uuid.New()), OwnerID: &userID, Name: new("Bio-Rend"), Type: new(product.Biostimulant)}.Build()
	foreign := fixtures.ProductBuilder{ID: new(uuid.New()), OwnerID: new(uuid.New()), Name: new("Altre")}.Build()
	tests := []struct {
		name          string
		query         cqs.Query
		role          user.Role
		findErr       error
		selectedErr   error
		expectedNames []string
		expectedErr   error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing listing", query: app.ListProductsQuery{UserID: userID}, findErr: errTest, expectedErr: errTest},
		{name: "a failing selection", query: app.ListProductsQuery{UserID: userID}, selectedErr: errTest, expectedErr: errTest},
		{name: "a member", query: app.ListProductsQuery{UserID: userID, Locale: "ca"}, role: user.RoleMember, expectedNames: []string{"aliette", "Bio-Rend", "Duaxo"}},
		{name: "an admin", query: app.ListProductsQuery{UserID: userID, Locale: "en"}, role: user.RoleAdmin, expectedNames: []string{"aliette", "Bio-Rend", "Duaxo"}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the visible products sorted by name with the user flags`, func(t *testing.T) {
			t.Parallel()
			repo := &ProductRepositoryMock{
				FindVisibleFunc: func(context.Context, uuid.UUID) ([]*product.Product, error) {
					return []*product.Product{duaxo, own, foreign, aliette}, tt.findErr
				},
				FindSelectedFunc: func(context.Context, uuid.UUID) ([]uuid.UUID, error) { return []uuid.UUID{duaxo.ID()}, tt.selectedErr },
			}

			result, err := app.NewListProducts(usersWithRole(tt.role, nil), repo, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.ProductView)
			require.True(t, ok)
			names := make([]string, 0, len(views))
			for i := range views {
				v := views[i]
				names = append(names, v.Name)
				require.Equal(t, v.ID != own.ID(), v.Catalog)
				require.Equal(t, v.ID != aliette.ID(), v.Mine)
				require.Equal(t, v.ID == own.ID() || tt.role == user.RoleAdmin, v.Editable)
			}
			require.Equal(t, tt.expectedNames, names)
		})
	}
}

func TestFindProduct_Handle(t *testing.T) {
	t.Parallel()
	userID := uuid.New()
	tests := []struct {
		name        string
		query       cqs.Query
		product     *product.Product
		findErr     error
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown product", query: app.FindProductQuery{UserID: userID}, findErr: product.ErrNotFound, expectedErr: product.ErrNotFound},
		{
			name: "a private product of another user", query: app.FindProductQuery{UserID: userID},
			product: fixtures.ProductBuilder{OwnerID: new(uuid.New())}.Build(), expectedErr: product.ErrNotFound,
		},
		{name: "an own product", query: app.FindProductQuery{UserID: userID}, product: fixtures.ProductBuilder{OwnerID: &userID}.Build()},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			repo := &ProductRepositoryMock{
				FindByIDFunc:     func(context.Context, uuid.UUID) (*product.Product, error) { return tt.product, tt.findErr },
				FindSelectedFunc: func(context.Context, uuid.UUID) ([]uuid.UUID, error) { return nil, nil },
			}

			labelID := uuid.New()
			photos := photosWith(fixtures.PhotoBuilder{ID: &labelID, ProductID: new(uuid.MustParse("8c2d4e6f-1a3b-4c5d-9e7f-2b4c6d8e0f1a"))}.Build())

			result, err := app.NewFindProduct(usersWithRole(user.RoleMember, nil), repo, photos, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := result.(app.ProductView)
			require.True(t, ok)
			require.Equal(t, "Duaxo", view.Name)
			require.Equal(t, "Compo", view.Brand)
			require.Equal(t, "fungicide", view.Type)
			require.Equal(t, "Difenoconazole", view.Composition)
			require.Equal(t, "5 ml/L", view.Dose)
			require.Equal(t, []string{"spray"}, view.Methods)
			require.True(t, view.Mine)
			require.True(t, view.Editable)
			require.False(t, view.Catalog)
			require.Equal(t, labelID, view.LabelID)
		})
	}
}
