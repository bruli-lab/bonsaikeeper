package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
)

type TreeInput struct {
	Name       string
	SpeciesID  uuid.UUID
	AcquiredOn string
	Source     string
	Status     string
	Notes      string
}

type TreeView struct {
	ID             uuid.UUID
	Name           string
	SpeciesID      uuid.UUID
	Species        string
	ScientificName string
	AcquiredOn     string
	Source         string
	Status         string
	Notes          string
	CoverID        uuid.UUID
	DeletedAt      time.Time
}

func (in *TreeInput) details() (tree.Details, error) {
	name, err := tree.ParseName(in.Name)
	if err != nil {
		return tree.Details{}, err
	}
	if in.SpeciesID == uuid.Nil {
		return tree.Details{}, tree.ErrInvalidSpecies
	}
	acquiredOn, err := tree.ParseDate(in.AcquiredOn)
	if err != nil {
		return tree.Details{}, err
	}
	source, err := tree.ParseSource(in.Source)
	if err != nil {
		return tree.Details{}, err
	}
	status, err := tree.ParseStatus(in.Status)
	if err != nil {
		return tree.Details{}, err
	}
	notes, err := tree.ParseNotes(in.Notes)
	if err != nil {
		return tree.Details{}, err
	}
	return tree.Details{Name: name, SpeciesID: in.SpeciesID, AcquiredOn: acquiredOn, Source: source, Status: status, Notes: notes}, nil
}

func newTreeView(t *tree.Tree, s *species.Species, cover uuid.UUID, locale string) TreeView {
	d := t.Details()
	view := TreeView{
		ID:         t.ID(),
		Name:       d.Name.String(),
		SpeciesID:  d.SpeciesID,
		AcquiredOn: d.AcquiredOn.String(),
		Source:     d.Source.String(),
		Status:     d.Status.String(),
		Notes:      d.Notes.String(),
		CoverID:    cover,
		DeletedAt:  t.DeletedAt(),
	}
	if s != nil {
		sv := newSpeciesView(s, locale)
		view.Species, view.ScientificName = sv.Name, sv.ScientificName
	}
	return view
}

type treeWriter struct {
	users   UserRepository
	species SpeciesRepository
	trees   TreeRepository
}

func (w treeWriter) prepare(ctx context.Context, ownerID uuid.UUID, input *TreeInput, at time.Time) (tree.Details, time.Time, error) {
	details, err := input.details()
	if err != nil {
		return tree.Details{}, time.Time{}, err
	}
	owner, err := w.users.FindByID(ctx, ownerID)
	if err != nil {
		return tree.Details{}, time.Time{}, err
	}
	_, err = w.species.FindByID(ctx, details.SpeciesID)
	switch {
	case errors.Is(err, species.ErrNotFound):
		return tree.Details{}, time.Time{}, tree.ErrInvalidSpecies
	case err != nil:
		return tree.Details{}, time.Time{}, err
	}
	return details, at.In(owner.Timezone().Location()), nil
}

func findOwnDeletedTree(ctx context.Context, trees TreeRepository, id, ownerID uuid.UUID) (*tree.Tree, error) {
	t, err := trees.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !t.OwnedBy(ownerID) || !t.Deleted() {
		return nil, tree.ErrNotFound
	}
	return t, nil
}

func findOwnTree(ctx context.Context, trees TreeRepository, id, ownerID uuid.UUID) (*tree.Tree, error) {
	t, err := trees.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !t.OwnedBy(ownerID) || t.Deleted() {
		return nil, tree.ErrNotFound
	}
	return t, nil
}
