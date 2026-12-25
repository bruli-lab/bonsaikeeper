package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestExport_Handle(t *testing.T) {
	t.Parallel()
	ownerID, treeID, productID, photoID, labelID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	at := time.Date(2026, time.December, 24, 18, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		query       cqs.Query
		tablesErr   error
		treesErr    error
		productsErr error
		photosErr   error
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing table read", query: app.ExportQuery{OwnerID: ownerID, At: at}, tablesErr: errTest, expectedErr: errTest},
		{name: "a failing tree list", query: app.ExportQuery{OwnerID: ownerID, At: at}, treesErr: errTest, expectedErr: errTest},
		{name: "a failing product list", query: app.ExportQuery{OwnerID: ownerID, At: at}, productsErr: errTest, expectedErr: errTest},
		{name: "a failing photo list", query: app.ExportQuery{OwnerID: ownerID, At: at}, photosErr: errTest, expectedErr: errTest},
		{name: "an owner with a deleted tree and a label", query: app.ExportQuery{OwnerID: ownerID, At: at}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected export`, func(t *testing.T) {
			t.Parallel()
			tables := &ExportReaderMock{SchemaFunc: schemaOf(5), TablesFunc: func(_ context.Context, id uuid.UUID) (map[string][]json.RawMessage, error) {
				require.Equal(t, ownerID, id)
				return map[string][]json.RawMessage{"trees": {json.RawMessage(`{"name":"Savina"}`)}}, tt.tablesErr
			}}
			trees := &TreeRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*tree.Tree, error) {
				return []*tree.Tree{fixtures.TreeBuilder{ID: &treeID, Name: new("Savina"), DeletedAt: &at}.Build()}, tt.treesErr
			}}
			products := &ProductRepositoryMock{FindVisibleFunc: func(context.Context, uuid.UUID) ([]*product.Product, error) {
				return []*product.Product{fixtures.ProductBuilder{ID: &productID, Name: new("Calci")}.Build()}, tt.productsErr
			}}
			photos := &PhotoRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*photo.Photo, error) {
				return []*photo.Photo{
					fixtures.PhotoBuilder{ID: &photoID, TreeID: &treeID, TakenOn: new("2025-05-10")}.Build(),
					fixtures.PhotoBuilder{ID: &labelID, ProductID: &productID, TakenOn: new("2025-06-01")}.Build(),
				}, tt.photosErr
			}}
			result, err := app.NewExport(products, trees, photos, tables, tracer()).Handle(t.Context(), tt.query)
			if tt.expectedErr != nil {
				require.IsType(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := result.(app.ExportView)
			require.True(t, ok)
			require.JSONEq(t, `{"format":"bonsai-keeper-export","version":1,"schema":5,
				"exported_at":"2026-12-24T18:00:00Z","tables":{"trees":[{"name":"Savina"}]}}`, string(view.Data))
			require.Equal(t, []app.ExportPhotoView{
				{ID: photoID, SubjectID: treeID, Subject: "Savina", TakenOn: "2025-05-10", Format: "jpeg"},
				{ID: labelID, SubjectID: productID, Subject: "Calci", Label: true, TakenOn: "2025-06-01", Format: "jpeg"},
			}, view.Photos)
		})
	}
}
