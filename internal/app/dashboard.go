package app

import (
	"context"
	"slices"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	DashboardQueryName = "dashboard"
	DashboardPhotos    = 8
)

type DashboardQuery struct {
	OwnerID uuid.UUID
	Locale  string
	Today   string
}

func (DashboardQuery) Name() string {
	return DashboardQueryName
}

type TreeCareView struct {
	Tree     TreeView
	LastCare *ApplicationView
}

type DashboardPhotoView struct {
	PhotoView
	Tree string
}

type DashboardView struct {
	Trees  []TreeCareView
	Photos []DashboardPhotoView
}

type Dashboard struct {
	reader applicationReader
	photos PhotoRepository
	tracer trace.Tracer
}

func (d *Dashboard) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := d.tracer.Start(ctx, "Dashboard")
	defer span.End()
	q, ok := query.(DashboardQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(DashboardQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("locale", q.Locale))
	today, err := care.ParseDate(q.Today)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := d.reader.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	applications, err := d.reader.applications.FindByOwner(ctx, q.OwnerID, &ApplicationFilter{})
	if err != nil {
		return nil, recordError(span, err)
	}
	covers, err := d.photos.Covers(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	latest, err := d.photos.FindLatest(ctx, q.OwnerID, DashboardPhotos)
	if err != nil {
		return nil, recordError(span, err)
	}
	view := DashboardView{Trees: names.lastCare(applications, covers, today, q.Locale), Photos: make([]DashboardPhotoView, 0, len(latest))}
	for _, p := range latest {
		view.Photos = append(view.Photos, DashboardPhotoView{PhotoView: newPhotoView(p, false), Tree: names.trees[p.TreeID()]})
	}
	span.SetAttributes(attribute.Int("trees.count", len(view.Trees)), attribute.Int("photos.count", len(view.Photos)))
	span.SetStatus(codes.Ok, "dashboard built")
	return view, nil
}

func (n *applicationNames) lastCare(applications []*care.Application, covers map[uuid.UUID]uuid.UUID, today care.Date, locale string) []TreeCareView {
	last := map[uuid.UUID]*care.Application{}
	for _, a := range applications {
		if a.Details().AppliedOn.After(today) {
			continue
		}
		for _, id := range a.TreeIDs() {
			if _, seen := last[id]; !seen {
				last[id] = a
			}
		}
	}
	views := make([]TreeCareView, 0, len(n.all))
	for _, t := range n.all {
		d := t.Details()
		if d.Status != tree.Active {
			continue
		}
		v := TreeCareView{Tree: newTreeView(t, n.byID[d.SpeciesID], covers[t.ID()], locale)}
		if a, ok := last[t.ID()]; ok {
			lastView := n.view(a)
			v.LastCare = &lastView
		}
		views = append(views, v)
	}
	slices.SortStableFunc(views, func(a, b TreeCareView) int {
		if byDate := compareCare(a.LastCare, b.LastCare); byDate != 0 {
			return byDate
		}
		return n.collator.CompareString(a.Tree.Name, b.Tree.Name)
	})
	return views
}

func compareCare(a, b *ApplicationView) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	return strings.Compare(a.AppliedOn, b.AppliedOn)
}

func NewDashboard(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, photos PhotoRepository, tracer trace.Tracer,
) *Dashboard {
	return &Dashboard{
		reader: applicationReader{species: speciesRepo, products: products, trees: trees, applications: applications}, photos: photos, tracer: tracer,
	}
}
