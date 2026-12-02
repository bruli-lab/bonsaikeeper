package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type dashboardCare struct {
	tree string
	care uuid.UUID
}

func TestDashboard_Handle(t *testing.T) {
	t.Parallel()
	coverID, latestID := uuid.New(), uuid.New()
	onlyFirst := []*care.Application{
		fixtures.ApplicationBuilder{
			ID: &firstApplied, OwnerID: &careOwnerID, ProductID: &calciumID, AppliedOn: new("2026-11-20"), TreeIDs: new([]uuid.UUID{bigJuniper}),
		}.Build(),
	}
	withFuture := append([]*care.Application{
		fixtures.ApplicationBuilder{
			ID: &secondApplied, OwnerID: &careOwnerID, ProductID: &calciumID, AppliedOn: new("2026-12-10"), TreeIDs: new([]uuid.UUID{bigJuniper, balconyOlive}),
		}.Build(),
	}, onlyFirst...)
	tests := []struct {
		name           string
		query          cqs.Query
		errs           careErrs
		applications   []*care.Application
		coversErr      error
		latestErr      error
		expectedErr    error
		expectedTrees  []dashboardCare
		expectedPhotos []string
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an invalid today", query: app.DashboardQuery{Today: "tomorrow"}, expectedErr: care.ErrInvalidAppliedOn},
		{name: "a failing tree lookup", query: app.DashboardQuery{}, errs: careErrs{trees: errTest}, expectedErr: errTest},
		{name: "a failing application list", query: app.DashboardQuery{}, errs: careErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing cover lookup", query: app.DashboardQuery{}, coversErr: errTest, expectedErr: errTest},
		{name: "a failing photo list", query: app.DashboardQuery{}, latestErr: errTest, expectedErr: errTest},
		{
			name: "every active tree cared the same day", query: app.DashboardQuery{},
			expectedTrees: []dashboardCare{
				{tree: "Savina gran", care: secondApplied}, {tree: "Savina petita", care: secondApplied}, {tree: "Ullastre del balcó", care: secondApplied},
			},
			expectedPhotos: []string{"Savina gran", "Ullastre del balcó"},
		},
		{
			name: "trees never cared", query: app.DashboardQuery{}, applications: onlyFirst,
			expectedTrees: []dashboardCare{
				{tree: "Savina petita"}, {tree: "Ullastre del balcó"}, {tree: "Savina gran", care: firstApplied},
			},
			expectedPhotos: []string{"Savina gran", "Ullastre del balcó"},
		},
		{
			name: "an application planned after today", query: app.DashboardQuery{}, applications: withFuture,
			expectedTrees: []dashboardCare{
				{tree: "Savina petita"}, {tree: "Ullastre del balcó"}, {tree: "Savina gran", care: firstApplied},
			},
			expectedPhotos: []string{"Savina gran", "Ullastre del balcó"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected dashboard`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.DashboardQuery); ok {
				today := "2026-12-01"
				if q.Today != "" {
					today = q.Today
				}
				query = app.DashboardQuery{OwnerID: careOwnerID, Locale: "ca", Today: today}
			}
			deps := newCareDeps(&tt.errs)
			if tt.applications != nil {
				deps.applications.FindByOwnerFunc = func(context.Context, uuid.UUID, *app.ApplicationFilter) ([]*care.Application, error) {
					return tt.applications, nil
				}
			}
			photos := &PhotoRepositoryMock{
				CoversFunc: func(context.Context, uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
					return map[uuid.UUID]uuid.UUID{bigJuniper: coverID}, tt.coversErr
				},
				FindLatestFunc: func(context.Context, uuid.UUID, int) ([]*photo.Photo, error) {
					return []*photo.Photo{
						fixtures.PhotoBuilder{ID: &latestID, OwnerID: &careOwnerID, TreeID: new(bigJuniper)}.Build(),
						fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, TreeID: new(balconyOlive)}.Build(),
					}, tt.latestErr
				},
			}

			result, err := app.NewDashboard(deps.species, deps.products, deps.trees, deps.applications, photos, tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := result.(app.DashboardView)
			require.True(t, ok)
			trees := make([]dashboardCare, 0, len(view.Trees))
			for _, v := range view.Trees {
				c := dashboardCare{tree: v.Tree.Name}
				if v.LastCare != nil {
					c.care = v.LastCare.ID
				}
				trees = append(trees, c)
			}
			require.Equal(t, tt.expectedTrees, trees)
			for _, v := range view.Trees {
				if v.Tree.ID == bigJuniper {
					require.Equal(t, coverID, v.Tree.CoverID)
					require.Equal(t, "Savina", v.Tree.Species)
				}
			}
			names := make([]string, 0, len(view.Photos))
			for _, p := range view.Photos {
				names = append(names, p.Tree)
			}
			require.Equal(t, tt.expectedPhotos, names)
			require.Equal(t, latestID, view.Photos[0].ID)
			latest := photos.FindLatestCalls()[0]
			require.Equal(t, careOwnerID, latest.OwnerID)
			require.Equal(t, app.DashboardPhotos, latest.Limit)
			require.Equal(t, app.ApplicationFilter{}, *deps.applications.FindByOwnerCalls()[0].Filter)
		})
	}
}
