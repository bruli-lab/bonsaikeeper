package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	ListCopiesQueryName        = "list_copies"
	FindCopyQueryName          = "find_copy"
	FindDueRecoveriesQueryName = "find_due_recoveries"
	maxCopyBytes               = 256 << 20
)

type copyReader struct {
	backups BackupRepository
	box     SecretBox
	stores  BackupStores
	tables  ExportReader
}

func (c *copyReader) open(ctx context.Context, ownerID uuid.UUID) (store BackupStore, folder string, err error) {
	b, err := c.backups.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, "", err
	}
	settings := b.Settings()
	secret, err := c.box.Open(ownerID, settings.SealedSecret)
	if err != nil {
		return nil, "", err
	}
	return c.stores.Open(&settings.Destination, secret), settings.Destination.Folder, nil
}

func (c *copyReader) read(ctx context.Context, store BackupStore, folder, day string, ownerID uuid.UUID) (*exportDocument, error) {
	data, err := store.Get(ctx, copyKey(folder, day), maxCopyBytes)
	if err != nil {
		return nil, err
	}
	schema, err := c.tables.Schema(ctx)
	if err != nil {
		return nil, err
	}
	return parseCopy(data, ownerID, schema)
}

func copyKey(folder, day string) string { return folder + "/data/" + day + ".json" }

func parseCopy(data []byte, ownerID uuid.UUID, schema int64) (*exportDocument, error) {
	var doc exportDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", backup.ErrInvalidCopy, err)
	}
	if doc.Format != exportFormat {
		return nil, backup.ErrInvalidCopy
	}
	if doc.Version > exportVersion || doc.Schema > schema {
		return nil, backup.ErrNewerCopy
	}
	var owner struct {
		ID uuid.UUID `json:"id"`
	}
	if len(doc.Tables["users"]) != 1 {
		return nil, backup.ErrInvalidCopy
	}
	if err := json.Unmarshal(doc.Tables["users"][0], &owner); err != nil || owner.ID == uuid.Nil {
		return nil, backup.ErrInvalidCopy
	}
	previous, current := []byte(owner.ID.String()), []byte(ownerID.String())
	for _, rows := range doc.Tables {
		for i := range rows {
			rows[i] = bytes.ReplaceAll(rows[i], previous, current)
		}
	}
	return &doc, nil
}

func canRecover(ctx context.Context, users UserRepository, recoveries RecoveryRepository, ownerID uuid.UUID) (bool, error) {
	err := checkRecoverable(ctx, users, recoveries, ownerID)
	if errors.Is(err, backup.ErrNotEmpty) {
		return false, nil
	}
	return err == nil, err
}

func checkRecoverable(ctx context.Context, users UserRepository, recoveries RecoveryRepository, ownerID uuid.UUID) error {
	if err := requireAdmin(ctx, users, ownerID); err != nil {
		return err
	}
	empty, err := recoveries.Empty(ctx, ownerID)
	if err != nil {
		return err
	}
	if !empty {
		return backup.ErrNotEmpty
	}
	return nil
}

type ListCopiesQuery struct{ OwnerID uuid.UUID }

func (ListCopiesQuery) Name() string { return ListCopiesQueryName }

type FindCopyQuery struct {
	OwnerID uuid.UUID
	Copy    string
}

func (FindCopyQuery) Name() string { return FindCopyQueryName }

type CopyView struct {
	Day   string
	Bytes int64
}

type CopiesView struct {
	Possible bool
	Copies   []CopyView
}

type CopyContentView struct {
	Possible     bool
	Day          string
	Trees        int
	Photos       int
	Applications int
	Works        int
}

type RecoveryDeps struct {
	Users      UserRepository
	Backups    BackupRepository
	Recoveries RecoveryRepository
	Tables     ExportReader
	Box        SecretBox
	Stores     BackupStores
}

func (d *RecoveryDeps) reader() copyReader {
	return copyReader{backups: d.Backups, box: d.Box, stores: d.Stores, tables: d.Tables}
}

type ListCopies struct {
	deps   RecoveryDeps
	reader copyReader
	tracer trace.Tracer
}

func (h *ListCopies) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := h.tracer.Start(ctx, "ListCopies")
	defer span.End()
	q, ok := query.(ListCopiesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListCopiesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	copies, err := h.list(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "copies listed")
	return copies, nil
}

func (h *ListCopies) list(ctx context.Context, ownerID uuid.UUID) (view CopiesView, err error) {
	if view.Possible, err = canRecover(ctx, h.deps.Users, h.deps.Recoveries, ownerID); err != nil {
		return view, err
	}
	store, folder, err := h.reader.open(ctx, ownerID)
	if err != nil {
		return view, err
	}
	prefix := folder + "/data/"
	stored, err := store.List(ctx, prefix)
	if err != nil {
		return view, err
	}
	view.Copies = make([]CopyView, 0, len(stored))
	for key, size := range stored {
		day, isData := strings.CutSuffix(strings.TrimPrefix(key, prefix), ".json")
		if _, err := backup.ParseCopy(day); isData && err == nil {
			view.Copies = append(view.Copies, CopyView{Day: day, Bytes: size})
		}
	}
	slices.SortFunc(view.Copies, func(a, b CopyView) int { return strings.Compare(b.Day, a.Day) })
	return view, nil
}

func NewListCopies(deps *RecoveryDeps, tracer trace.Tracer) *ListCopies {
	return &ListCopies{deps: *deps, reader: deps.reader(), tracer: tracer}
}

type FindCopy struct {
	deps   RecoveryDeps
	reader copyReader
	tracer trace.Tracer
}

func (h *FindCopy) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := h.tracer.Start(ctx, "FindCopy")
	defer span.End()
	q, ok := query.(FindCopyQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindCopyQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	doc, possible, err := h.find(ctx, &q)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "copy read")
	return CopyContentView{
		Possible: possible,
		Day:      q.Copy, Trees: len(doc.Tables["trees"]), Photos: len(doc.Tables["photos"]), Applications: len(doc.Tables["care_applications"]),
		Works: len(doc.Tables["tree_works"]),
	}, nil
}

func (h *FindCopy) find(ctx context.Context, q *FindCopyQuery) (doc *exportDocument, possible bool, err error) {
	day, err := backup.ParseCopy(q.Copy)
	if err != nil {
		return nil, false, err
	}
	if possible, err = canRecover(ctx, h.deps.Users, h.deps.Recoveries, q.OwnerID); err != nil {
		return nil, false, err
	}
	store, folder, err := h.reader.open(ctx, q.OwnerID)
	if err != nil {
		return nil, false, err
	}
	doc, err = h.reader.read(ctx, store, folder, day, q.OwnerID)
	return doc, possible, err
}

func NewFindCopy(deps *RecoveryDeps, tracer trace.Tracer) *FindCopy {
	return &FindCopy{deps: *deps, reader: deps.reader(), tracer: tracer}
}

type RecoveryView struct {
	Possible    bool
	Copy        string
	Waiting     bool
	StartedAt   time.Time
	Loaded      bool
	FinishedAt  time.Time
	FailedSince time.Time
	Reason      string
	Photos      int
	Missing     int
	Total       int
}

func findRecovery(ctx context.Context, users UserRepository, recoveries RecoveryRepository, ownerID uuid.UUID) (RecoveryView, error) {
	var view RecoveryView
	err := checkRecoverable(ctx, users, recoveries, ownerID)
	switch {
	case err == nil:
		view.Possible = true
	case !isNotRecoverable(err):
		return view, err
	}
	found, err := recoveries.FindByOwner(ctx, ownerID)
	if errors.Is(err, backup.ErrRecoveryNotFound) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	d := found.Data()
	view.Copy, view.Waiting, view.StartedAt, view.Loaded = d.Copy, !d.RequestedAt.IsZero(), d.StartedAt, found.Loaded()
	view.FinishedAt, view.FailedSince, view.Reason = d.FinishedAt, d.FailedSince, string(d.Reason)
	view.Photos, view.Missing, view.Total = d.Recovered.Photos, d.Recovered.Missing, d.Recovered.Total
	return view, nil
}

type FindDueRecoveriesQuery struct{ Now time.Time }

func (FindDueRecoveriesQuery) Name() string { return FindDueRecoveriesQueryName }

type FindDueRecoveries struct {
	recoveries RecoveryRepository
	tracer     trace.Tracer
}

func (h *FindDueRecoveries) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := h.tracer.Start(ctx, "FindDueRecoveries")
	defer span.End()
	q, ok := query.(FindDueRecoveriesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindDueRecoveriesQueryName, query.Name()))
	}
	unfinished, err := h.recoveries.FindUnfinished(ctx)
	if err != nil {
		return nil, recordError(span, err)
	}
	due := make([]uuid.UUID, 0, len(unfinished))
	for _, r := range unfinished {
		if r.Due(q.Now) {
			due = append(due, r.OwnerID())
		}
	}
	span.SetStatus(codes.Ok, "due recoveries found")
	return due, nil
}

func NewFindDueRecoveries(recoveries RecoveryRepository, tracer trace.Tracer) *FindDueRecoveries {
	return &FindDueRecoveries{recoveries: recoveries, tracer: tracer}
}
