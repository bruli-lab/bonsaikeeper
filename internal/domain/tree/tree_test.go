package tree_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC)

func invalidDetails() map[string]struct {
	details     tree.Details
	expectedErr error
} {
	valid := fixtures.TreeBuilder{}.Details()
	with := func(change func(d *tree.Details)) tree.Details {
		d := valid
		change(&d)
		return d
	}
	return map[string]struct {
		details     tree.Details
		expectedErr error
	}{
		"no name":              {with(func(d *tree.Details) { d.Name = tree.Name{} }), tree.ErrInvalidName},
		"no species":           {with(func(d *tree.Details) { d.SpeciesID = uuid.Nil }), tree.ErrInvalidSpecies},
		"a date in the future": {with(func(d *tree.Details) { d.AcquiredOn = tree.DateOf(now.AddDate(0, 0, 1)) }), tree.ErrInvalidAcquiredOn},
		"an unknown source":    {with(func(d *tree.Details) { d.Source = "market" }), tree.ErrInvalidSource},
		"no status":            {with(func(d *tree.Details) { d.Status = "" }), tree.ErrInvalidStatus},
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	t.Run(`Given valid details acquired today,
	when New function is called,
	then it returns a tree of the owner`, func(t *testing.T) {
		t.Parallel()
		details := fixtures.TreeBuilder{AcquiredOn: new("2026-12-03"), Source: new(tree.UnknownSource)}.Details()
		id := uuid.New()

		tr, err := tree.New(id, ownerID, &details, now)

		require.NoError(t, err)
		require.Equal(t, id, tr.ID())
		require.Equal(t, ownerID, tr.OwnerID())
		require.True(t, tr.OwnedBy(ownerID))
		require.False(t, tr.OwnedBy(uuid.New()))
		require.Equal(t, details, tr.Details())
		require.Equal(t, now, tr.CreatedAt())
		require.Equal(t, now, tr.UpdatedAt())
	})

	t.Run(`Given details without acquisition date,
	when New function is called,
	then it is accepted`, func(t *testing.T) {
		t.Parallel()
		details := fixtures.TreeBuilder{AcquiredOn: new("")}.Details()

		tr, err := tree.New(uuid.New(), ownerID, &details, now)

		require.NoError(t, err)
		require.True(t, tr.Details().AcquiredOn.IsZero())
	})

	t.Run(`Given no owner,
	when New function is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		details := fixtures.TreeBuilder{}.Details()

		_, err := tree.New(uuid.New(), uuid.Nil, &details, now)

		require.ErrorIs(t, err, tree.ErrInvalidOwner)
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given `+name+`,
		when New function is called,
		then it returns a validation error`, func(t *testing.T) {
			t.Parallel()

			_, err := tree.New(uuid.New(), ownerID, &tt.details, now)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

func TestTree_Update(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree,
	when it is updated with valid details,
	then it keeps the new details and the update time`, func(t *testing.T) {
		t.Parallel()
		tr := fixtures.TreeBuilder{}.Build()
		details := fixtures.TreeBuilder{Name: new("Om"), Status: new(tree.Dead)}.Details()

		require.NoError(t, tr.Update(&details, now))

		require.Equal(t, details, tr.Details())
		require.Equal(t, now, tr.UpdatedAt())
		require.Equal(t, fixtures.CreatedAt, tr.CreatedAt())
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given `+name+`,
		when the tree is updated,
		then it returns a validation error and keeps the old details`, func(t *testing.T) {
			t.Parallel()
			tr := fixtures.TreeBuilder{}.Build()

			err := tr.Update(&tt.details, now)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, fixtures.TreeBuilder{}.Details(), tr.Details())
		})
	}
}

func TestTree_SetCover(t *testing.T) {
	t.Parallel()
	t.Run(`Given a tree without cover,
	when a photo is set as its cover,
	then it keeps the photo and the update time`, func(t *testing.T) {
		t.Parallel()
		tr := fixtures.TreeBuilder{}.Build()
		photoID := uuid.New()
		require.Equal(t, uuid.Nil, tr.Cover())

		tr.SetCover(photoID, now)

		require.Equal(t, photoID, tr.Cover())
		require.Equal(t, now, tr.UpdatedAt())
		require.Equal(t, fixtures.TreeBuilder{}.Details(), tr.Details())
	})
}

func TestTree_Delete(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		status         tree.Status
		delete         bool
		expectedActive bool
	}{
		{name: "an active tree", status: tree.Active, expectedActive: true},
		{name: "a sold tree", status: tree.Sold},
		{name: "a deleted active tree", status: tree.Active, delete: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is checked,
		then it is active only when its status is active and it is not deleted`, func(t *testing.T) {
			t.Parallel()
			tr := fixtures.TreeBuilder{Status: &tt.status}.Build()

			if tt.delete {
				tr.Delete(now)
			}

			require.Equal(t, tt.expectedActive, tr.IsActive())
			require.Equal(t, tt.delete, tr.Deleted())
			if tt.delete {
				require.Equal(t, now, tr.DeletedAt())
				require.Equal(t, now, tr.UpdatedAt())
				require.Equal(t, fixtures.TreeBuilder{Status: &tt.status}.Details(), tr.Details())
			}
		})
	}
}

func TestTree_Recover(t *testing.T) {
	t.Parallel()
	t.Run(`Given a deleted tree,
	when it is recovered,
	then it is no longer deleted and keeps its details`, func(t *testing.T) {
		t.Parallel()
		tr := fixtures.TreeBuilder{DeletedAt: new(now)}.Build()
		later := now.Add(time.Hour)

		tr.Recover(later)

		require.False(t, tr.Deleted())
		require.True(t, tr.DeletedAt().IsZero())
		require.True(t, tr.IsActive())
		require.Equal(t, later, tr.UpdatedAt())
		require.Equal(t, fixtures.TreeBuilder{}.Details(), tr.Details())
	})
}
