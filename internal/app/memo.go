package app

import (
	"context"
	"errors"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
)

type MemoInput struct {
	Title   string
	Notes   string
	TreeIDs []uuid.UUID
	On      string
	Repeat  RepeatInput
}

type MemoView struct {
	ID          uuid.UUID
	Title       string
	Notes       string
	Trees       []NamedRef
	CaseID      uuid.UUID
	Unit        string
	Every       int
	Weekdays    []int
	MonthBy     string
	EndsOn      string
	Count       int
	SeasonEnd   string
	StartOn     string
	NextOn      string
	DueOn       string
	PostponedTo string
	Upcoming    []string
}

type DoneMemoView struct {
	ID     uuid.UUID
	Title  string
	Notes  string
	Trees  []NamedRef
	CaseID uuid.UUID
	DueOn  string
	DoneOn string
}

type DoneMemosView struct {
	Items []DoneMemoView
	More  bool
}

func (v *MemoView) TreeNames() string { return joinNames(v.Trees) }

func (v *DoneMemoView) TreeNames() string { return joinNames(v.Trees) }

func joinNames(refs []NamedRef) string {
	names := make([]string, 0, len(refs))
	for _, r := range refs {
		names = append(names, r.Name)
	}
	return strings.Join(names, ", ")
}

type memoPlan struct {
	details memo.Details
	repeat  care.Repeat
	on      care.Date
}

func (in *MemoInput) parse() (memoPlan, error) {
	title, err := memo.ParseTitle(in.Title)
	if err != nil {
		return memoPlan{}, err
	}
	notes, err := care.ParseNotes(in.Notes)
	if err != nil {
		return memoPlan{}, memo.ErrInvalidNotes
	}
	on, err := care.ParseDate(in.On)
	if err != nil {
		return memoPlan{}, memo.ErrInvalidDueOn
	}
	repeat, err := in.Repeat.repeat()
	if err != nil {
		return memoPlan{}, err
	}
	return memoPlan{details: memo.Details{Title: title, Notes: notes}, repeat: repeat, on: on}, nil
}

type memoWriter struct {
	users UserRepository
	trees TreeRepository
	cases CaseRepository
	memos MemoRepository
}

func (w *memoWriter) checkTrees(ctx context.Context, treeIDs []uuid.UUID, ownerID uuid.UUID) error {
	for _, treeID := range treeIDs {
		t, err := findOwnTree(ctx, w.trees, treeID, ownerID)
		if errors.Is(err, tree.ErrNotFound) {
			return memo.ErrInvalidTree
		}
		if err != nil {
			return err
		}
		if !t.IsActive() {
			return memo.ErrInactiveTree
		}
	}
	return nil
}

func (w *memoWriter) checkCase(ctx context.Context, caseID, ownerID uuid.UUID, treeIDs, added []uuid.UUID) error {
	if caseID == uuid.Nil {
		return nil
	}
	if len(treeIDs) == 0 {
		return memo.ErrNoCaseTrees
	}
	c, err := findOwnCase(ctx, w.cases, caseID, ownerID)
	if err != nil {
		return err
	}
	if !c.IsOpen() {
		return health.ErrCaseClosed
	}
	for _, treeID := range added {
		if !c.Includes(treeID) {
			return health.ErrTreeNotInCase
		}
	}
	return nil
}

func findOwnMemo(ctx context.Context, memos MemoRepository, id, ownerID uuid.UUID) (*memo.Memo, error) {
	m, err := memos.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !m.OwnedBy(ownerID) {
		return nil, memo.ErrNotFound
	}
	return m, nil
}

func findOwnDoneMemo(ctx context.Context, done DoneMemoRepository, id, ownerID uuid.UUID) (*memo.Done, error) {
	d, err := done.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !d.OwnedBy(ownerID) {
		return nil, memo.ErrDoneNotFound
	}
	return d, nil
}

func memoViewOf(m *memo.Memo, names map[uuid.UUID]string) MemoView {
	d, r := m.Details(), m.Repeat()
	v := MemoView{
		ID: m.ID(), Title: d.Title.String(), Notes: d.Notes.String(), Trees: namedTrees(m.TreeIDs(), names), CaseID: m.CaseID(),
		Unit: r.Unit().String(), Every: r.Every(), MonthBy: r.MonthBy().String(), EndsOn: r.EndsOn().String(), Count: r.Count(),
		SeasonEnd: r.SeasonEndAfter(m.NextOn()).String(), StartOn: m.StartOn().String(), NextOn: m.NextOn().String(), DueOn: m.DueOn().String(),
		PostponedTo: m.PostponedTo().String(),
	}
	for _, wd := range r.Weekdays(m.StartOn()) {
		v.Weekdays = append(v.Weekdays, int(wd))
	}
	return v
}

func doneMemoViewOf(d *memo.Done, names map[uuid.UUID]string) DoneMemoView {
	details := d.Details()
	return DoneMemoView{
		ID: d.ID(), Title: details.Title.String(), Notes: details.Notes.String(), Trees: namedTrees(d.TreeIDs(), names), CaseID: d.CaseID(),
		DueOn: d.DueOn().String(), DoneOn: d.DoneOn().String(),
	}
}
