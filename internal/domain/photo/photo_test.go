package photo_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	now       = time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	validFile = photo.File{Format: photo.JPEG, Width: 4000, Height: 3000, Bytes: 3 << 20}
)

func mustDate(value string) photo.Date {
	d, err := photo.ParseDate(value)
	if err != nil {
		panic(err)
	}
	return d
}

func TestNewTreePhoto(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		ownerID     uuid.UUID
		treeID      uuid.UUID
		file        photo.File
		takenOn     photo.Date
		expectedErr error
	}{
		{name: "no tree", ownerID: uuid.New(), file: validFile, takenOn: mustDate("2025-01-01"), expectedErr: photo.ErrInvalidSubject},
		{name: "no owner", treeID: uuid.New(), file: validFile, takenOn: mustDate("2025-01-01"), expectedErr: photo.ErrInvalidOwner},
		{name: "no date", ownerID: uuid.New(), treeID: uuid.New(), file: validFile, expectedErr: photo.ErrInvalidTakenOn},
		{name: "a date after today", ownerID: uuid.New(), treeID: uuid.New(), file: validFile, takenOn: mustDate("2026-12-02"), expectedErr: photo.ErrInvalidTakenOn},
		{
			name: "an unknown format", ownerID: uuid.New(), treeID: uuid.New(), file: photo.File{Format: "gif", Width: 1, Height: 1, Bytes: 1},
			takenOn: mustDate("2025-01-01"), expectedErr: photo.ErrUnsupportedFormat,
		},
		{
			name: "no pixels", ownerID: uuid.New(), treeID: uuid.New(), file: photo.File{Format: photo.PNG, Height: 1, Bytes: 1},
			takenOn: mustDate("2025-01-01"), expectedErr: photo.ErrInvalidImage,
		},
		{
			name: "too many bytes", ownerID: uuid.New(), treeID: uuid.New(), file: photo.File{Format: photo.PNG, Width: 1, Height: 1, Bytes: photo.MaxBytes + 1},
			takenOn: mustDate("2025-01-01"), expectedErr: photo.ErrTooLarge,
		},
		{
			name: "too many pixels", ownerID: uuid.New(), treeID: uuid.New(), file: photo.File{Format: photo.PNG, Width: 10000, Height: 5001, Bytes: 1},
			takenOn: mustDate("2025-01-01"), expectedErr: photo.ErrTooManyPixels,
		},
		{name: "valid data", ownerID: uuid.New(), treeID: uuid.New(), file: validFile, takenOn: mustDate("2026-12-01")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewTreePhoto is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()

			p, err := photo.NewTreePhoto(id, tt.ownerID, tt.treeID, tt.file, tt.takenOn, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, id, p.ID())
			require.Equal(t, tt.treeID, p.TreeID())
			require.Equal(t, uuid.Nil, p.ProductID())
			require.False(t, p.IsLabel())
			require.True(t, p.OwnedBy(tt.ownerID))
			require.Equal(t, tt.file, p.File())
			require.Equal(t, "2026-12-01", p.TakenOn().String())
			require.Empty(t, p.Caption().String())
			require.Equal(t, now, p.CreatedAt())
			require.Equal(t, now, p.UpdatedAt())
			require.Equal(t, "image/jpeg", p.ContentType(photo.Original))
		})
	}
}

func TestNewLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		productID   uuid.UUID
		file        photo.File
		expectedErr error
	}{
		{name: "no product", file: validFile, expectedErr: photo.ErrInvalidSubject},
		{name: "an invalid file", productID: uuid.New(), file: photo.File{Format: photo.PNG}, expectedErr: photo.ErrInvalidImage},
		{name: "valid data", productID: uuid.New(), file: photo.File{Format: photo.PNG, Width: 10, Height: 10, Bytes: 10}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewLabel is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			p, err := photo.NewLabel(uuid.New(), uuid.New(), tt.productID, tt.file, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.True(t, p.IsLabel())
			require.Equal(t, tt.productID, p.ProductID())
			require.Equal(t, "image/png", p.ContentType(photo.Original))
			require.Equal(t, "image/jpeg", p.ContentType(photo.Thumb))
			require.ErrorIs(t, p.Describe(mustDate("2025-01-01"), photo.Caption{}, now), photo.ErrInvalidSubject)
		})
	}
}

func TestPhoto_Describe(t *testing.T) {
	t.Parallel()
	later := now.Add(time.Hour)
	tests := []struct {
		name        string
		takenOn     photo.Date
		expectedErr error
	}{
		{name: "no date", expectedErr: photo.ErrInvalidTakenOn},
		{name: "a date after today", takenOn: mustDate("2026-12-02"), expectedErr: photo.ErrInvalidTakenOn},
		{name: "a past date", takenOn: mustDate("2020-02-29")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Describe is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			p, err := photo.NewTreePhoto(uuid.New(), uuid.New(), uuid.New(), validFile, mustDate("2025-01-01"), now)
			require.NoError(t, err)
			caption, err := photo.ParseCaption("Repotted")
			require.NoError(t, err)

			err = p.Describe(tt.takenOn, caption, later)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, "2025-01-01", p.TakenOn().String())
				return
			}
			require.NoError(t, err)
			require.Equal(t, "2020-02-29", p.TakenOn().String())
			require.Equal(t, "Repotted", p.Caption().String())
			require.Equal(t, later, p.UpdatedAt())
		})
	}
}

func TestPhoto_LinkCase(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree photo,
	when LinkCase method is called,
	then it belongs to the case`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.PhotoBuilder{}.Build()
		caseID := uuid.New()

		require.NoError(t, p.LinkCase(caseID))
		require.Equal(t, caseID, p.CaseID())
	})

	t.Run(`Given a product label,
	when LinkCase method is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.PhotoBuilder{ProductID: new(uuid.New())}.Build()

		require.ErrorIs(t, p.LinkCase(uuid.New()), photo.ErrInvalidSubject)
		require.Equal(t, uuid.Nil, p.CaseID())
	})
}
