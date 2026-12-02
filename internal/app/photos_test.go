package app_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	defaultTreeID    = uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a")
	defaultProductID = uuid.MustParse("8c2d4e6f-1a3b-4c5d-9e7f-2b4c6d8e0f1a")
)

func photosWith(photos ...*photo.Photo) *PhotoRepositoryMock {
	return &PhotoRepositoryMock{
		FindByIDFunc: func(_ context.Context, id uuid.UUID) (*photo.Photo, error) {
			for _, p := range photos {
				if p.ID() == id {
					return p, nil
				}
			}
			return nil, photo.ErrNotFound
		},
		FindByTreeFunc: func(_ context.Context, treeID uuid.UUID) ([]*photo.Photo, error) {
			var found []*photo.Photo
			for _, p := range photos {
				if p.TreeID() == treeID {
					found = append(found, p)
				}
			}
			return found, nil
		},
		FindLabelFunc: func(_ context.Context, productID uuid.UUID) (*photo.Photo, error) {
			for _, p := range photos {
				if p.ProductID() == productID {
					return p, nil
				}
			}
			return nil, photo.ErrNotFound
		},
		CoversFunc: func(context.Context, uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
			return map[uuid.UUID]uuid.UUID{}, nil
		},
		AddFunc: func(context.Context, *photo.Photo) error { return nil },
		ReplaceLabelFunc: func(_ context.Context, p *photo.Photo) (uuid.UUID, error) {
			for _, old := range photos {
				if old.ProductID() == p.ProductID() {
					return old.ID(), nil
				}
			}
			return uuid.Nil, nil
		},
		UpdateFunc: func(context.Context, *photo.Photo) error { return nil },
		DeleteFunc: func(context.Context, uuid.UUID) error { return nil },
	}
}

func storageWith(deleteErr error) *PhotoStorageMock {
	return &PhotoStorageMock{
		PutFunc: func(context.Context, uuid.UUID, photo.Size, string, []byte) error { return nil },
		GetFunc: func(context.Context, uuid.UUID, photo.Size) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("image bytes")), nil
		},
		DeleteFunc: func(context.Context, uuid.UUID) error { return deleteErr },
	}
}

func processorWith(takenAt time.Time, err error) *ImageProcessorMock {
	return &ImageProcessorMock{ProcessFunc: func(context.Context, []byte) (*app.ProcessedImage, error) {
		if err != nil {
			return nil, err
		}
		return &app.ProcessedImage{
			File:    photo.File{Format: photo.PNG, Width: 3000, Height: 4000, Bytes: 11},
			TakenAt: takenAt,
			Medium:  []byte("medium"),
			Thumb:   []byte("thumb"),
		}, nil
	}}
}

func treesOwnedBy(ownerID uuid.UUID, findErr error) *TreeRepositoryMock {
	return &TreeRepositoryMock{
		FindByIDFunc: func(_ context.Context, id uuid.UUID) (*tree.Tree, error) {
			if findErr != nil {
				return nil, findErr
			}
			return fixtures.TreeBuilder{ID: &id, OwnerID: &ownerID}.Build(), nil
		},
		UpdateFunc: func(context.Context, *tree.Tree) error { return nil },
	}
}

func TestUploadTreePhoto_Handle(t *testing.T) {
	t.Parallel()
	taken := time.Date(2025, time.April, 2, 18, 30, 0, 0, time.UTC)
	tests := []struct {
		name            string
		cmd             cqs.Command
		treeOwner       uuid.UUID
		takenAt         time.Time
		processErr      error
		putErr, addErr  error
		inCase          string
		expectedErr     error
		expectedTakenOn string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a tree of another user", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, treeOwner: uuid.New(), expectedErr: tree.ErrNotFound},
		{name: "a file over the limit", cmd: app.UploadTreePhotoCmd{Data: make([]byte, photo.MaxBytes+1), At: now}, expectedErr: photo.ErrTooLarge},
		{
			name: "an unsupported image", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now},
			processErr: photo.ErrUnsupportedFormat, expectedErr: photo.ErrUnsupportedFormat,
		},
		{name: "a failing storage", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, putErr: errTest, expectedErr: errTest},
		{name: "a failing repository", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, addErr: errTest, expectedErr: errTest},
		{name: "a photo with the date taken", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, takenAt: taken, expectedTakenOn: "2025-04-02"},
		{
			name: "a photo without the date taken late in the evening", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC)},
			expectedTakenOn: "2026-12-02",
		},
		{
			name: "a photo taken in the future", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now},
			takenAt: now.AddDate(1, 0, 0), expectedTakenOn: "2026-12-01",
		},
		{name: "a case of another user", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, inCase: "foreign", expectedErr: health.ErrCaseNotFound},
		{name: "a case without the tree", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, inCase: "other tree", expectedErr: health.ErrTreeNotInCase},
		{name: "a photo for a case of the tree", cmd: app.UploadTreePhotoCmd{Data: []byte("x"), At: now}, inCase: "tree", expectedTakenOn: "2026-12-01"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			ownerID, id, treeID := uuid.New(), uuid.New(), uuid.New()
			treeOwner := ownerID
			if tt.treeOwner != uuid.Nil {
				treeOwner = tt.treeOwner
			}
			caseID := uuid.Nil
			if tt.inCase != "" {
				caseID = uuid.New()
			}
			cmd := tt.cmd
			if c, ok := cmd.(app.UploadTreePhotoCmd); ok {
				c.ID, c.OwnerID, c.TreeID, c.CaseID = id, ownerID, treeID, caseID
				cmd = c
			}
			caseOwner, caseTree := ownerID, treeID
			switch tt.inCase {
			case "foreign":
				caseOwner = uuid.New()
			case "other tree":
				caseTree = uuid.New()
			}
			cases := &CaseRepositoryMock{FindByIDFunc: func(_ context.Context, id uuid.UUID) (*health.Case, error) {
				return fixtures.CaseBuilder{ID: &id, OwnerID: &caseOwner, Trees: &[]health.CaseTree{{TreeID: caseTree}}}.Build(), nil
			}}
			photos, storage, images := photosWith(), storageWith(nil), processorWith(tt.takenAt, tt.processErr)
			photos.AddFunc = func(context.Context, *photo.Photo) error { return tt.addErr }
			storage.PutFunc = func(context.Context, uuid.UUID, photo.Size, string, []byte) error { return tt.putErr }

			_, err := app.NewUploadTreePhoto(usersWithRole(user.RoleMember, nil), treesOwnedBy(treeOwner, nil), cases, photos, storage, images, tracer()).
				Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.putErr != nil || tt.addErr != nil {
					require.Equal(t, id, storage.DeleteCalls()[0].ID)
				}
				if tt.addErr == nil {
					require.Empty(t, photos.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			puts := storage.PutCalls()
			require.Len(t, puts, 3)
			require.Equal(t, []photo.Size{photo.Original, photo.Medium, photo.Thumb}, []photo.Size{puts[0].Size, puts[1].Size, puts[2].Size})
			require.Equal(t, []string{"image/png", "image/jpeg", "image/jpeg"}, []string{puts[0].ContentType, puts[1].ContentType, puts[2].ContentType})
			require.Equal(t, "medium", string(puts[1].Data))
			saved := photos.AddCalls()[0].P
			require.Equal(t, id, saved.ID())
			require.Equal(t, ownerID, saved.OwnerID())
			require.Equal(t, treeID, saved.TreeID())
			require.Equal(t, tt.expectedTakenOn, saved.TakenOn().String())
			require.Equal(t, caseID, saved.CaseID())
			require.Equal(t, 3000, saved.File().Width)
			require.Empty(t, storage.DeleteCalls())
		})
	}
}

func TestDescribePhoto_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	valid := app.DescribePhotoCmd{ID: uuid.New(), OwnerID: ownerID, TakenOn: "2025-06-01", Caption: "  After  repotting ", At: now}
	with := func(change func(c *app.DescribePhotoCmd)) app.DescribePhotoCmd {
		c := valid
		change(&c)
		return c
	}
	tests := []struct {
		name        string
		cmd         cqs.Command
		stored      *photo.Photo
		updateErr   error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a wrong date", cmd: with(func(c *app.DescribePhotoCmd) { c.TakenOn = "2025-02-30" }), expectedErr: photo.ErrInvalidTakenOn},
		{name: "a long caption", cmd: with(func(c *app.DescribePhotoCmd) { c.Caption = strings.Repeat("x", 301) }), expectedErr: photo.ErrInvalidCaption},
		{name: "an unknown photo", cmd: valid, expectedErr: photo.ErrNotFound},
		{name: "a photo of another user", cmd: valid, stored: fixtures.PhotoBuilder{ID: &valid.ID}.Build(), expectedErr: photo.ErrNotFound},
		{name: "a label", cmd: valid, stored: fixtures.PhotoBuilder{ID: &valid.ID, OwnerID: &ownerID, ProductID: new(uuid.New())}.Build(), expectedErr: photo.ErrNotFound},
		{
			name: "a date after today", cmd: with(func(c *app.DescribePhotoCmd) { c.TakenOn = "2026-12-02" }),
			stored: fixtures.PhotoBuilder{ID: &valid.ID, OwnerID: &ownerID}.Build(), expectedErr: photo.ErrInvalidTakenOn,
		},
		{name: "a failing update", cmd: valid, stored: fixtures.PhotoBuilder{ID: &valid.ID, OwnerID: &ownerID}.Build(), updateErr: errTest, expectedErr: errTest},
		{name: "valid data", cmd: valid, stored: fixtures.PhotoBuilder{ID: &valid.ID, OwnerID: &ownerID}.Build()},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			photos := photosWith()
			if tt.stored != nil {
				photos = photosWith(tt.stored)
			}
			photos.UpdateFunc = func(context.Context, *photo.Photo) error { return tt.updateErr }

			_, err := app.NewDescribePhoto(usersWithRole(user.RoleMember, nil), photos, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := photos.UpdateCalls()[0].P
			require.Equal(t, "2025-06-01", saved.TakenOn().String())
			require.Equal(t, "After repotting", saved.Caption().String())
			require.Equal(t, now, saved.UpdatedAt().UTC())
		})
	}
}

func TestDeletePhoto_Handle(t *testing.T) {
	t.Parallel()
	ownerID, id := uuid.New(), uuid.New()
	tests := []struct {
		name        string
		cmd         cqs.Command
		owner       uuid.UUID
		deleteErr   error
		storageErr  error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a photo of another user", cmd: app.DeletePhotoCmd{ID: id, OwnerID: ownerID}, owner: uuid.New(), expectedErr: photo.ErrNotFound},
		{name: "a failing delete", cmd: app.DeletePhotoCmd{ID: id, OwnerID: ownerID}, owner: ownerID, deleteErr: errTest, expectedErr: errTest},
		{name: "a failing storage", cmd: app.DeletePhotoCmd{ID: id, OwnerID: ownerID}, owner: ownerID, storageErr: errTest},
		{name: "an own photo", cmd: app.DeletePhotoCmd{ID: id, OwnerID: ownerID}, owner: ownerID},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			photos := photosWith(fixtures.PhotoBuilder{ID: &id, OwnerID: &tt.owner}.Build())
			photos.DeleteFunc = func(context.Context, uuid.UUID) error { return tt.deleteErr }
			storage := storageWith(tt.storageErr)

			_, err := app.NewDeletePhoto(photos, storage, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, storage.DeleteCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, id, photos.DeleteCalls()[0].ID)
			require.Equal(t, id, storage.DeleteCalls()[0].ID)
		})
	}
}

func TestSetTreeCover_Handle(t *testing.T) {
	t.Parallel()
	ownerID, treeID, photoID := uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name        string
		cmd         cqs.Command
		treeOwner   uuid.UUID
		photoTree   uuid.UUID
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a tree of another user", cmd: app.SetTreeCoverCmd{TreeID: treeID, PhotoID: photoID, OwnerID: ownerID}, treeOwner: uuid.New(), expectedErr: tree.ErrNotFound},
		{
			name: "a photo of another tree", cmd: app.SetTreeCoverCmd{TreeID: treeID, PhotoID: photoID, OwnerID: ownerID},
			treeOwner: ownerID, photoTree: uuid.New(), expectedErr: photo.ErrNotFound,
		},
		{name: "a photo of the tree", cmd: app.SetTreeCoverCmd{TreeID: treeID, PhotoID: photoID, OwnerID: ownerID, At: now}, treeOwner: ownerID, photoTree: treeID},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			trees := treesOwnedBy(tt.treeOwner, nil)
			photos := photosWith(fixtures.PhotoBuilder{ID: &photoID, OwnerID: &ownerID, TreeID: &tt.photoTree}.Build())

			_, err := app.NewSetTreeCover(trees, photos, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, trees.UpdateCalls())
				return
			}
			require.NoError(t, err)
			saved := trees.UpdateCalls()[0].T
			require.Equal(t, photoID, saved.Cover())
			require.Equal(t, now, saved.UpdatedAt())
		})
	}
}

func TestUploadLabel_Handle(t *testing.T) {
	t.Parallel()
	actorID, id, previousID := uuid.New(), uuid.New(), uuid.New()
	catalog := fixtures.ProductBuilder{}.Build()
	tests := []struct {
		name        string
		cmd         cqs.Command
		role        user.Role
		previous    bool
		processErr  error
		replaceErr  error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "a member and a catalog product", cmd: app.UploadLabelCmd{ID: id, ProductID: catalog.ID(), ActorID: actorID},
			role: user.RoleMember, expectedErr: user.ErrForbidden,
		},
		{
			name: "an invalid image", cmd: app.UploadLabelCmd{ID: id, ProductID: catalog.ID(), ActorID: actorID}, role: user.RoleAdmin,
			processErr: photo.ErrInvalidImage, expectedErr: photo.ErrInvalidImage,
		},
		{
			name: "a failing repository", cmd: app.UploadLabelCmd{ID: id, ProductID: catalog.ID(), ActorID: actorID, At: now}, role: user.RoleAdmin,
			replaceErr: errTest, expectedErr: errTest,
		},
		{name: "a first label", cmd: app.UploadLabelCmd{ID: id, ProductID: catalog.ID(), ActorID: actorID, At: now}, role: user.RoleAdmin},
		{name: "a new label", cmd: app.UploadLabelCmd{ID: id, ProductID: catalog.ID(), ActorID: actorID, At: now}, role: user.RoleAdmin, previous: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			products := &ProductRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*product.Product, error) { return catalog, nil }}
			photos := photosWith()
			if tt.previous {
				photos = photosWith(fixtures.PhotoBuilder{ID: &previousID, ProductID: new(catalog.ID())}.Build())
			}
			if tt.replaceErr != nil {
				photos.ReplaceLabelFunc = func(context.Context, *photo.Photo) (uuid.UUID, error) { return uuid.Nil, tt.replaceErr }
			}
			storage := storageWith(nil)

			_, err := app.NewUploadLabel(usersWithRole(tt.role, nil), products, photos, storage, processorWith(time.Time{}, tt.processErr), tracer()).
				Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.replaceErr != nil {
					require.Equal(t, id, storage.DeleteCalls()[0].ID)
				}
				return
			}
			require.NoError(t, err)
			saved := photos.ReplaceLabelCalls()[0].P
			require.Equal(t, catalog.ID(), saved.ProductID())
			require.Equal(t, actorID, saved.OwnerID())
			require.True(t, saved.IsLabel())
			if tt.previous {
				require.Equal(t, previousID, storage.DeleteCalls()[0].ID)
				return
			}
			require.Empty(t, storage.DeleteCalls())
		})
	}
}

func TestDeleteLabel_Handle(t *testing.T) {
	t.Parallel()
	actorID, labelID := uuid.New(), uuid.New()
	own := fixtures.ProductBuilder{OwnerID: &actorID}.Build()
	tests := []struct {
		name        string
		cmd         cqs.Command
		label       bool
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a product without label", cmd: app.DeleteLabelCmd{ProductID: own.ID(), ActorID: actorID}, expectedErr: photo.ErrNotFound},
		{name: "a product of another user", cmd: app.DeleteLabelCmd{ProductID: own.ID(), ActorID: uuid.New()}, label: true, expectedErr: product.ErrNotFound},
		{name: "a product with label", cmd: app.DeleteLabelCmd{ProductID: own.ID(), ActorID: actorID}, label: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			products := &ProductRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*product.Product, error) { return own, nil }}
			photos := photosWith()
			if tt.label {
				photos = photosWith(fixtures.PhotoBuilder{ID: &labelID, OwnerID: &actorID, ProductID: new(own.ID())}.Build())
			}
			storage := storageWith(nil)

			_, err := app.NewDeleteLabel(usersWithRole(user.RoleMember, nil), products, photos, storage, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, storage.DeleteCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, labelID, photos.DeleteCalls()[0].ID)
			require.Equal(t, labelID, storage.DeleteCalls()[0].ID)
		})
	}
}

func TestListTreePhotos_Handle(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	newer, older := uuid.New(), uuid.New()
	stored := []*photo.Photo{
		fixtures.PhotoBuilder{ID: &newer, OwnerID: &ownerID, TakenOn: new("2026-05-01")}.Build(),
		fixtures.PhotoBuilder{ID: &older, OwnerID: &ownerID, TakenOn: new("2024-05-01"), Caption: new("")}.Build(),
	}
	tests := []struct {
		name          string
		query         cqs.Query
		cover         uuid.UUID
		expectedErr   error
		expectedCover uuid.UUID
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a tree of another user", query: app.ListTreePhotosQuery{TreeID: defaultTreeID, OwnerID: uuid.New()}, expectedErr: tree.ErrNotFound},
		{name: "a tree without cover", query: app.ListTreePhotosQuery{TreeID: defaultTreeID, OwnerID: ownerID}, expectedCover: newer},
		{name: "a tree with cover", query: app.ListTreePhotosQuery{TreeID: defaultTreeID, OwnerID: ownerID}, cover: older, expectedCover: older},
		{name: "a tree with a missing cover", query: app.ListTreePhotosQuery{TreeID: defaultTreeID, OwnerID: ownerID}, cover: uuid.New(), expectedCover: newer},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			trees := &TreeRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*tree.Tree, error) {
				return fixtures.TreeBuilder{OwnerID: &ownerID, Cover: &tt.cover}.Build(), nil
			}}

			result, err := app.NewListTreePhotos(trees, photosWith(stored...), tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.PhotoView)
			require.True(t, ok)
			require.Len(t, views, 2)
			require.Equal(t, app.PhotoView{
				ID: newer, TreeID: defaultTreeID, TakenOn: "2026-05-01", Caption: "After the spring pruning.", Width: 4000, Height: 3000,
				MediumWidth: 1600, MediumHeight: 1200, ThumbWidth: 480, ThumbHeight: 360, Cover: tt.expectedCover == newer,
			}, views[0])
			require.Equal(t, tt.expectedCover == older, views[1].Cover)
		})
	}
}

func TestReadPhoto_Handle(t *testing.T) {
	t.Parallel()
	userID, treePhoto, catalogLabel, privateLabel, orphanLabel := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	privateID, orphanID := uuid.New(), uuid.New()
	photos := photosWith(
		fixtures.PhotoBuilder{ID: &treePhoto, OwnerID: &userID, File: &photo.File{Format: photo.WebP, Width: 10, Height: 10, Bytes: 10}}.Build(),
		fixtures.PhotoBuilder{ID: &catalogLabel, ProductID: &defaultProductID}.Build(),
		fixtures.PhotoBuilder{ID: &privateLabel, ProductID: &privateID}.Build(),
		fixtures.PhotoBuilder{ID: &orphanLabel, ProductID: &orphanID}.Build(),
	)
	products := &ProductRepositoryMock{FindByIDFunc: func(_ context.Context, id uuid.UUID) (*product.Product, error) {
		switch id {
		case defaultProductID:
			return fixtures.ProductBuilder{}.Build(), nil
		case privateID:
			return fixtures.ProductBuilder{ID: &privateID, OwnerID: new(uuid.New())}.Build(), nil
		}
		return nil, product.ErrNotFound
	}}
	tests := []struct {
		name                string
		query               cqs.Query
		getErr              error
		expectedErr         error
		expectedContentType string
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown size", query: app.ReadPhotoQuery{ID: treePhoto, UserID: userID, Size: "huge"}, expectedErr: photo.ErrNotFound},
		{name: "an unknown photo", query: app.ReadPhotoQuery{ID: uuid.New(), UserID: userID, Size: "thumb"}, expectedErr: photo.ErrNotFound},
		{name: "a tree photo of another user", query: app.ReadPhotoQuery{ID: treePhoto, UserID: uuid.New(), Size: "thumb"}, expectedErr: photo.ErrNotFound},
		{name: "the label of a private product of another user", query: app.ReadPhotoQuery{ID: privateLabel, UserID: userID, Size: "thumb"}, expectedErr: photo.ErrNotFound},
		{name: "the label of a deleted product", query: app.ReadPhotoQuery{ID: orphanLabel, UserID: userID, Size: "thumb"}, expectedErr: photo.ErrNotFound},
		{name: "a failing storage", query: app.ReadPhotoQuery{ID: treePhoto, UserID: userID, Size: "thumb"}, getErr: errTest, expectedErr: errTest},
		{name: "the original of an own photo", query: app.ReadPhotoQuery{ID: treePhoto, UserID: userID, Size: "original"}, expectedContentType: "image/webp"},
		{name: "the thumbnail of an own photo", query: app.ReadPhotoQuery{ID: treePhoto, UserID: userID, Size: "thumb"}, expectedContentType: "image/jpeg"},
		{name: "the label of a catalog product", query: app.ReadPhotoQuery{ID: catalogLabel, UserID: userID, Size: "medium"}, expectedContentType: "image/jpeg"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			storage := storageWith(nil)
			if tt.getErr != nil {
				storage.GetFunc = func(context.Context, uuid.UUID, photo.Size) (io.ReadCloser, error) { return nil, tt.getErr }
			}

			result, err := app.NewReadPhoto(products, photos, storage, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			file, ok := result.(app.PhotoFile)
			require.True(t, ok)
			defer func() { require.NoError(t, file.Body.Close()) }()
			require.Equal(t, tt.expectedContentType, file.ContentType)
			data, err := io.ReadAll(file.Body)
			require.NoError(t, err)
			require.Equal(t, "image bytes", string(data))
		})
	}
}
