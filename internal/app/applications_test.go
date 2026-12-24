package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	careOwnerID   = uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f")
	juniperID     = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000001")
	oliveID       = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000002")
	pineID        = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000003")
	calciumID     = uuid.MustParse("d0d0d0d0-0000-4000-8000-000000000001")
	soapID        = uuid.MustParse("d0d0d0d0-0000-4000-8000-000000000002")
	strangerProd  = uuid.MustParse("d0d0d0d0-0000-4000-8000-000000000003")
	bigJuniper    = uuid.MustParse("e0e0e0e0-0000-4000-8000-000000000001")
	smallJuniper  = uuid.MustParse("e0e0e0e0-0000-4000-8000-000000000002")
	soldJuniper   = uuid.MustParse("e0e0e0e0-0000-4000-8000-000000000003")
	balconyOlive  = uuid.MustParse("e0e0e0e0-0000-4000-8000-000000000004")
	blackPine     = uuid.MustParse("e0e0e0e0-0000-4000-8000-000000000005")
	firstApplied  = uuid.MustParse("f0f0f0f0-0000-4000-8000-000000000001")
	secondApplied = uuid.MustParse("f0f0f0f0-0000-4000-8000-000000000002")
	validCare     = app.ApplicationInput{
		Products: []app.ProductDoseInput{{ProductID: calciumID, Dose: " 1  ml/L "}}, AppliedOn: "2026-12-01", Method: "watering", Notes: " Evening. ",
	}
)

func withCareInput(change func(in *app.ApplicationInput)) app.ApplicationInput {
	in := validCare
	in.Products = slices.Clone(in.Products)
	change(&in)
	return in
}

func careTree(id, speciesID uuid.UUID, name string, status tree.Status) *tree.Tree {
	return fixtures.TreeBuilder{ID: &id, OwnerID: &careOwnerID, SpeciesID: &speciesID, Name: &name, Status: &status}.Build()
}

func careTrees() []*tree.Tree {
	return []*tree.Tree{
		careTree(bigJuniper, juniperID, "Savina gran", tree.Active),
		careTree(smallJuniper, juniperID, "Savina petita", tree.Active),
		careTree(soldJuniper, juniperID, "Savina venuda", tree.Sold),
		careTree(balconyOlive, oliveID, "Ullastre del balcó", tree.Active),
		careTree(blackPine, pineID, "Pi negre", tree.Dead),
	}
}

func careProducts() []*product.Product {
	stranger := uuid.New()
	return []*product.Product{
		fixtures.ProductBuilder{ID: &calciumID, Name: new("Calci"), Brand: new(""), Type: new(product.Fertilizer)}.Build(),
		fixtures.ProductBuilder{ID: &soapID, OwnerID: &careOwnerID, Name: new("Sabó potàssic"), Brand: new("Massó"), Type: new(product.Insecticide)}.Build(),
		fixtures.ProductBuilder{ID: &strangerProd, OwnerID: &stranger, Name: new("Secret")}.Build(),
	}
}

func careSpecies() []*species.Species {
	return []*species.Species{
		fixtures.SpeciesBuilder{ID: &juniperID, ScientificName: new("Juniperus sabina"), Catalan: new("Savina"), English: new("Juniper")}.Build(),
		fixtures.SpeciesBuilder{ID: &oliveID, ScientificName: new("Olea europaea var. sylvestris"), Catalan: new("Ullastre"), English: new("Wild olive")}.Build(),
		fixtures.SpeciesBuilder{ID: &pineID, ScientificName: new("Pinus thunbergii"), Catalan: new("Pi negre"), English: new("Black pine")}.Build(),
	}
}

type careErrs struct {
	user, product, trees, find, write, list, species, visible error
	stored                                                    *care.Application
}

type careDeps struct {
	users        *UserRepositoryMock
	products     *ProductRepositoryMock
	trees        *TreeRepositoryMock
	species      *SpeciesRepositoryMock
	applications *ApplicationRepositoryMock
}

func newCareDeps(errs *careErrs) careDeps {
	stored := errs.stored
	if stored == nil {
		stored = fixtures.ApplicationBuilder{ID: &firstApplied, OwnerID: &careOwnerID}.Build()
	}
	return careDeps{
		users: usersWithRole(user.RoleMember, errs.user),
		products: &ProductRepositoryMock{
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*product.Product, error) {
				if errs.product != nil {
					return nil, errs.product
				}
				for _, p := range careProducts() {
					if p.ID() == id {
						return p, nil
					}
				}
				return nil, product.ErrNotFound
			},
			FindVisibleFunc: func(_ context.Context, userID uuid.UUID) ([]*product.Product, error) {
				if errs.visible != nil {
					return nil, errs.visible
				}
				var visible []*product.Product
				for _, p := range careProducts() {
					if p.VisibleTo(userID) {
						visible = append(visible, p)
					}
				}
				return visible, nil
			},
		},
		trees: &TreeRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*tree.Tree, error) {
			if errs.trees != nil {
				return nil, errs.trees
			}
			return careTrees(), nil
		}},
		species: &SpeciesRepositoryMock{FindAllFunc: func(context.Context) ([]*species.Species, error) {
			if errs.species != nil {
				return nil, errs.species
			}
			return careSpecies(), nil
		}},
		applications: &ApplicationRepositoryMock{
			FindByIDFunc: func(context.Context, uuid.UUID) (*care.Application, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				return stored, nil
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID, *app.ApplicationFilter) ([]*care.Application, error) {
				if errs.list != nil {
					return nil, errs.list
				}
				return []*care.Application{
					fixtures.ApplicationBuilder{
						ID: &secondApplied, OwnerID: &careOwnerID, AppliedOn: new("2026-11-30"),
						Products:   new([]care.ProductDose{fixtures.ProductDose(soapID, "3 ml/L"), fixtures.ProductDose(calciumID, "")}),
						SpeciesIDs: new([]uuid.UUID{oliveID, juniperID}), TreeIDs: new([]uuid.UUID{smallJuniper, balconyOlive, bigJuniper, uuid.New()}),
					}.Build(),
					fixtures.ApplicationBuilder{
						ID: &firstApplied, OwnerID: &careOwnerID, ProductID: &calciumID, AppliedOn: new("2026-11-20"), Method: new(product.Watering),
						SpeciesIDs: new([]uuid.UUID{juniperID}), TreeIDs: new([]uuid.UUID{bigJuniper}),
					}.Build(),
				}, nil
			},
			AddFunc:    func(context.Context, *care.Application, ...app.SkippedSchedule) error { return errs.write },
			UpdateFunc: func(context.Context, *care.Application) error { return errs.write },
			DeleteFunc: func(context.Context, uuid.UUID) error { return errs.write },
		},
	}
}

func TestLogApplication_Handle(t *testing.T) {
	t.Parallel()
	allSpecies := []uuid.UUID{juniperID, oliveID, pineID}
	logCmd := func(in app.ApplicationInput, speciesIDs []uuid.UUID) app.LogApplicationCmd {
		return app.LogApplicationCmd{Input: in, SpeciesIDs: speciesIDs}
	}
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        careErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "no species", cmd: logCmd(validCare, nil), expectedErr: care.ErrInvalidSpecies},
		{name: "no product", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Products = nil }), allSpecies), expectedErr: care.ErrInvalidProduct},
		{
			name: "an empty product", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Products = []app.ProductDoseInput{{Dose: "1 g"}} }), allSpecies),
			expectedErr: care.ErrInvalidProduct,
		},
		{
			name: "the same product twice",
			cmd: logCmd(withCareInput(func(in *app.ApplicationInput) {
				in.Products = []app.ProductDoseInput{{ProductID: calciumID}, {ProductID: soapID}, {ProductID: calciumID}}
			}), allSpecies),
			expectedErr: care.ErrDuplicateProduct,
		},
		{name: "no date", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.AppliedOn = "" }), allSpecies), expectedErr: care.ErrInvalidAppliedOn},
		{name: "an unknown method", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Method = "injection" }), allSpecies), expectedErr: care.ErrInvalidMethod},
		{
			name: "a too long dose", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Products[0].Dose = string(make([]rune, 81)) }), allSpecies),
			expectedErr: care.ErrInvalidDose,
		},
		{name: "invalid notes", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Notes = "a\x00b" }), allSpecies), expectedErr: care.ErrInvalidNotes},
		{name: "an unknown owner", cmd: logCmd(validCare, allSpecies), errs: careErrs{user: user.ErrNotFound}, expectedErr: user.ErrNotFound},
		{
			name: "an unknown product", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) {
				in.Products = append(in.Products, app.ProductDoseInput{ProductID: uuid.New()})
			}), allSpecies),
			expectedErr: care.ErrInvalidProduct,
		},
		{
			name: "a private product of another user", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Products[0].ProductID = strangerProd }), allSpecies),
			expectedErr: care.ErrInvalidProduct,
		},
		{name: "a failing product lookup", cmd: logCmd(validCare, allSpecies), errs: careErrs{product: errTest}, expectedErr: errTest},
		{name: "a failing tree lookup", cmd: logCmd(validCare, allSpecies), errs: careErrs{trees: errTest}, expectedErr: errTest},
		{name: "a species without active trees", cmd: logCmd(validCare, []uuid.UUID{pineID}), expectedErr: care.ErrNoTrees},
		{name: "a failing write", cmd: logCmd(validCare, allSpecies), errs: careErrs{write: errTest}, expectedErr: errTest},
		{
			name: "an automated watering without a valid dosing",
			cmd: logCmd(withCareInput(func(in *app.ApplicationInput) {
				in.Method, in.Dosing = "fertigation", app.DosingInput{WaterLitres: "10", MixMl: "a lot"}
			}), allSpecies),
			expectedErr: care.ErrInvalidDosing,
		},
		{
			name: "an automated watering with too much product",
			cmd: logCmd(withCareInput(func(in *app.ApplicationInput) {
				in.Method, in.Dosing, in.Products[0].Dose = "fertigation", app.DosingInput{WaterLitres: "10", MixMl: "60"}, "7 ml/L"
			}), allSpecies),
			expectedErr: care.ErrTooConcentrated,
		},
		{name: "valid data", cmd: logCmd(withCareInput(func(in *app.ApplicationInput) { in.Dosing = app.DosingInput{WaterLitres: "10", MixMl: "60"} }), allSpecies)},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			cmd := tt.cmd
			if c, ok := cmd.(app.LogApplicationCmd); ok {
				c.ID, c.OwnerID, c.At = id, careOwnerID, now
				cmd = c
			}
			deps := newCareDeps(&tt.errs)

			_, err := app.NewLogApplication(deps.users, deps.products, deps.trees, deps.applications, newScheduleRepo(&scheduleErrs{}), tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if !errors.Is(tt.expectedErr, errTest) {
					require.Empty(t, deps.applications.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			require.Len(t, deps.applications.AddCalls(), 1)
			saved := deps.applications.AddCalls()[0].A
			d := saved.Details()
			require.Equal(t, id, saved.ID())
			require.Equal(t, careOwnerID, saved.OwnerID())
			require.Equal(t, []care.ProductDose{fixtures.ProductDose(calciumID, "1 ml/L")}, d.Products)
			require.Equal(t, "2026-12-01", d.AppliedOn.String())
			require.Equal(t, product.Watering, d.Method)
			require.True(t, d.Dosing.IsZero())
			require.Equal(t, "Evening.", d.Notes.String())
			require.Equal(t, []uuid.UUID{juniperID, oliveID}, saved.SpeciesIDs())
			require.Equal(t, []uuid.UUID{bigJuniper, smallJuniper, balconyOlive}, saved.TreeIDs())
			require.Equal(t, now.In(saved.CreatedAt().Location()), saved.CreatedAt())
			require.Equal(t, "Europe/Madrid", saved.CreatedAt().Location().String())
		})
	}
}

func TestUpdateApplication_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cmd           cqs.Command
		errs          careErrs
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "some of its trees", cmd: app.UpdateApplicationCmd{Input: validCare, TreeIDs: []uuid.UUID{balconyOlive}},
			errs: careErrs{stored: fixtures.ApplicationBuilder{
				ID: &firstApplied, OwnerID: &careOwnerID, TreeIDs: new([]uuid.UUID{bigJuniper, balconyOlive}),
			}.Build()},
			expectedTrees: []uuid.UUID{balconyOlive},
		},
		{name: "none of its trees", cmd: app.UpdateApplicationCmd{Input: validCare, TreeIDs: []uuid.UUID{}}, expectedErr: care.ErrInvalidTrees},
		{name: "a tree it does not have", cmd: app.UpdateApplicationCmd{Input: validCare, TreeIDs: []uuid.UUID{bigJuniper}}, expectedErr: care.ErrInvalidTrees},
		{name: "an unknown application", cmd: app.UpdateApplicationCmd{Input: validCare}, errs: careErrs{find: care.ErrNotFound}, expectedErr: care.ErrNotFound},
		{
			name: "an application of another user", cmd: app.UpdateApplicationCmd{Input: validCare},
			errs: careErrs{stored: fixtures.ApplicationBuilder{OwnerID: new(uuid.New())}.Build()}, expectedErr: care.ErrNotFound,
		},
		{
			name: "an invalid date", cmd: app.UpdateApplicationCmd{Input: withCareInput(func(in *app.ApplicationInput) { in.AppliedOn = "2026-13-01" })},
			expectedErr: care.ErrInvalidAppliedOn,
		},
		{
			name:        "a private product of another user",
			cmd:         app.UpdateApplicationCmd{Input: withCareInput(func(in *app.ApplicationInput) { in.Products[0].ProductID = strangerProd })},
			expectedErr: care.ErrInvalidProduct,
		},
		{name: "a failing write", cmd: app.UpdateApplicationCmd{Input: validCare}, errs: careErrs{write: errTest}, expectedErr: errTest},
		{name: "valid data", cmd: app.UpdateApplicationCmd{Input: validCare}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.UpdateApplicationCmd); ok {
				c.ID, c.OwnerID, c.At = firstApplied, careOwnerID, now
				cmd = c
			}
			deps := newCareDeps(&tt.errs)

			_, err := app.NewUpdateApplication(deps.users, deps.products, deps.applications, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, deps.applications.UpdateCalls(), 1)
			saved := deps.applications.UpdateCalls()[0].A
			require.Equal(t, []uuid.UUID{calciumID}, care.ProductIDs(saved.Details().Products))
			require.Equal(t, "2026-12-01", saved.Details().AppliedOn.String())
			require.Equal(t, product.Watering, saved.Details().Method)
			expectedTrees := tt.expectedTrees
			if expectedTrees == nil {
				expectedTrees = []uuid.UUID{uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a")}
			}
			require.Equal(t, expectedTrees, saved.TreeIDs())
			require.True(t, now.Equal(saved.UpdatedAt()))
		})
	}
}

func TestDeleteApplication_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        careErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown application", cmd: app.DeleteApplicationCmd{}, errs: careErrs{find: care.ErrNotFound}, expectedErr: care.ErrNotFound},
		{
			name: "an application of another user", cmd: app.DeleteApplicationCmd{},
			errs: careErrs{stored: fixtures.ApplicationBuilder{OwnerID: new(uuid.New())}.Build()}, expectedErr: care.ErrNotFound,
		},
		{name: "a failing delete", cmd: app.DeleteApplicationCmd{}, errs: careErrs{write: errTest}, expectedErr: errTest},
		{name: "an application of the user", cmd: app.DeleteApplicationCmd{}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.DeleteApplicationCmd); ok {
				c.ID, c.OwnerID = firstApplied, careOwnerID
				cmd = c
			}
			deps := newCareDeps(&tt.errs)

			_, err := app.NewDeleteApplication(deps.applications, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, deps.applications.DeleteCalls(), 1)
			require.Equal(t, firstApplied, deps.applications.DeleteCalls()[0].ID)
		})
	}
}

func soapView(locale string) app.ApplicationView {
	named := []app.NamedRef{{ID: juniperID, Name: "Savina"}, {ID: oliveID, Name: "Ullastre"}}
	if locale == "en" {
		named = []app.NamedRef{{ID: juniperID, Name: "Juniper"}, {ID: oliveID, Name: "Wild olive"}}
	}
	return app.ApplicationView{
		ID: secondApplied, AppliedOn: "2026-11-30", Method: "spray", Notes: "In the evening, without wind.", Species: named,
		Products: app.ProductDoses{
			{ID: soapID, Name: "Sabó potàssic", Brand: "Massó", Type: "insecticide", Dose: "3 ml/L"},
			{ID: calciumID, Name: "Calci", Type: "fertilizer"},
		},
		Trees: []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}, {ID: balconyOlive, Name: "Ullastre del balcó"}},
	}
}

func TestListApplications_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		query          cqs.Query
		errs           careErrs
		expectedErr    error
		expectedIDs    []uuid.UUID
		expectedFilter app.ApplicationFilter
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListApplicationsQuery{}, errs: careErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing product lookup", query: app.ListApplicationsQuery{}, errs: careErrs{visible: errTest}, expectedErr: errTest},
		{name: "a failing species lookup", query: app.ListApplicationsQuery{}, errs: careErrs{species: errTest}, expectedErr: errTest},
		{name: "a failing tree lookup", query: app.ListApplicationsQuery{}, errs: careErrs{trees: errTest}, expectedErr: errTest},
		{name: "no filters", query: app.ListApplicationsQuery{}, expectedIDs: []uuid.UUID{secondApplied, firstApplied}},
		{
			name: "dates and a tree", query: app.ListApplicationsQuery{From: "2026-11-01", To: "2026-11-30", TreeID: bigJuniper},
			expectedIDs: []uuid.UUID{secondApplied, firstApplied},
			expectedFilter: app.ApplicationFilter{
				From: care.DateOf(now.AddDate(0, -1, 0)), To: care.DateOf(now.AddDate(0, 0, -1)), TreeID: bigJuniper,
			},
		},
		{name: "invalid dates", query: app.ListApplicationsQuery{From: "yesterday", To: "2026-02-30"}, expectedIDs: []uuid.UUID{secondApplied, firstApplied}},
		{name: "a product", query: app.ListApplicationsQuery{ProductID: soapID}, expectedIDs: []uuid.UUID{secondApplied}},
		{name: "a product of a mix", query: app.ListApplicationsQuery{ProductID: calciumID}, expectedIDs: []uuid.UUID{secondApplied, firstApplied}},
		{name: "a product type", query: app.ListApplicationsQuery{Type: "insecticide"}, expectedIDs: []uuid.UUID{secondApplied}},
		{name: "a product type of a mix", query: app.ListApplicationsQuery{Type: "fertilizer"}, expectedIDs: []uuid.UUID{secondApplied, firstApplied}},
		{name: "a type without applications", query: app.ListApplicationsQuery{Type: "acaricide"}, expectedIDs: []uuid.UUID{}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.ListApplicationsQuery); ok {
				q.OwnerID, q.Locale = careOwnerID, "ca"
				query = q
			}
			deps := newCareDeps(&tt.errs)

			result, err := app.NewListApplications(deps.species, deps.products, deps.trees, deps.applications, tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.ApplicationView)
			require.True(t, ok)
			ids := make([]uuid.UUID, 0, len(views))
			for _, v := range views {
				ids = append(ids, v.ID)
			}
			require.Equal(t, tt.expectedIDs, ids)
			call := deps.applications.FindByOwnerCalls()[0]
			require.Equal(t, careOwnerID, call.OwnerID)
			require.Equal(t, tt.expectedFilter, *call.Filter)
			if len(views) > 0 && views[0].ID == secondApplied {
				require.Equal(t, soapView("ca"), views[0])
			}
		})
	}
}

func TestFindApplication_Handle(t *testing.T) {
	t.Parallel()
	stored := fixtures.ApplicationBuilder{
		ID: &secondApplied, OwnerID: &careOwnerID, AppliedOn: new("2026-11-30"),
		Products:   new([]care.ProductDose{fixtures.ProductDose(soapID, "3 ml/L"), fixtures.ProductDose(calciumID, "")}),
		SpeciesIDs: new([]uuid.UUID{oliveID, juniperID}), TreeIDs: new([]uuid.UUID{smallJuniper, balconyOlive, bigJuniper}),
	}.Build()
	tests := []struct {
		name        string
		query       cqs.Query
		errs        careErrs
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown application", query: app.FindApplicationQuery{}, errs: careErrs{find: care.ErrNotFound}, expectedErr: care.ErrNotFound},
		{
			name: "an application of another user", query: app.FindApplicationQuery{},
			errs: careErrs{stored: fixtures.ApplicationBuilder{OwnerID: new(uuid.New())}.Build()}, expectedErr: care.ErrNotFound,
		},
		{name: "a failing name lookup", query: app.FindApplicationQuery{}, errs: careErrs{stored: stored, species: errTest}, expectedErr: errTest},
		{name: "an application of the user", query: app.FindApplicationQuery{}, errs: careErrs{stored: stored}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.FindApplicationQuery); ok {
				q.ID, q.OwnerID, q.Locale = secondApplied, careOwnerID, "en"
				query = q
			}
			deps := newCareDeps(&tt.errs)

			result, err := app.NewFindApplication(deps.species, deps.products, deps.trees, deps.applications, tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, soapView("en"), result)
		})
	}
	t.Run(`Given an automated watering of two products,
	when Handle method is called,
	then the view has the recipe of the mix`, func(t *testing.T) {
		t.Parallel()
		watering := fixtures.ApplicationBuilder{
			ID: &secondApplied, OwnerID: &careOwnerID, Method: new(care.Fertigation),
			Products: new([]care.ProductDose{fixtures.ProductDose(soapID, "2 ml/L"), fixtures.ProductDose(calciumID, "1,5 g/L")}),
		}.Build()
		deps := newCareDeps(&careErrs{stored: watering})

		result, err := app.NewFindApplication(deps.species, deps.products, deps.trees, deps.applications, tracer()).Handle(
			t.Context(), app.FindApplicationQuery{ID: secondApplied, OwnerID: careOwnerID, Locale: "ca"},
		)

		require.NoError(t, err)
		view, ok := result.(app.ApplicationView)
		require.True(t, ok)
		require.Equal(t, &app.RecipeView{
			WaterLitres: 10, MixMl: 60, MaxRate: 6, WaterMl: 40,
			Items: []app.RecipeItemView{{Name: "Sabó potàssic", Amount: 20, Unit: "ml"}, {Name: "Calci", Amount: 15, Unit: "g"}},
		}, view.Recipe)
	})
}
