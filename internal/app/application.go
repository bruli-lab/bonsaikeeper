package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type ProductDoseInput struct {
	ProductID uuid.UUID
	Dose      string
}

type ApplicationInput struct {
	Products  []ProductDoseInput
	AppliedOn string
	Method    string
	Dosing    DosingInput
	Notes     string
}

type NamedRef struct {
	ID   uuid.UUID
	Name string
}

type ProductDoseView struct {
	ID    uuid.UUID
	Name  string
	Brand string
	Type  string
	Dose  string
}

type ProductDoses []ProductDoseView

func (p ProductDoses) Names() string {
	names := make([]string, 0, len(p))
	for _, v := range p {
		names = append(names, v.Name)
	}
	return strings.Join(names, " + ")
}

func (p ProductDoses) Types() []string {
	var types []string
	for _, v := range p {
		if v.Type != "" && !slices.Contains(types, v.Type) {
			types = append(types, v.Type)
		}
	}
	return types
}

func (p ProductDoses) Has(match func(v *ProductDoseView) bool) bool {
	for i := range p {
		if match(&p[i]) {
			return true
		}
	}
	return false
}

type ApplicationView struct {
	ID        uuid.UUID
	AppliedOn string
	Products  ProductDoses
	Method    string
	Recipe    *RecipeView
	Notes     string
	Species   []NamedRef
	Trees     []NamedRef
	CaseID    uuid.UUID
}

func parseProducts(inputs []ProductDoseInput) ([]care.ProductDose, error) {
	products := make([]care.ProductDose, 0, len(inputs))
	for _, in := range inputs {
		if in.ProductID == uuid.Nil {
			return nil, care.ErrInvalidProduct
		}
		dose, err := care.ParseDose(in.Dose)
		if err != nil {
			return nil, err
		}
		products = append(products, care.ProductDose{ProductID: in.ProductID, Dose: dose})
	}
	if len(products) == 0 {
		return nil, care.ErrInvalidProduct
	}
	return products, nil
}

func checkVisibleProducts(ctx context.Context, repo ProductRepository, ownerID uuid.UUID, products []care.ProductDose) error {
	for _, p := range products {
		if err := checkVisibleProduct(ctx, repo, ownerID, p.ProductID); err != nil {
			return err
		}
	}
	return nil
}

func (in *ApplicationInput) details() (care.Details, error) {
	products, err := parseProducts(in.Products)
	if err != nil {
		return care.Details{}, err
	}
	appliedOn, err := care.ParseDate(in.AppliedOn)
	if err != nil {
		return care.Details{}, err
	}
	method, err := care.ParseMethod(in.Method)
	if err != nil {
		return care.Details{}, err
	}
	dosing, err := in.Dosing.forMethod(method)
	if err != nil {
		return care.Details{}, err
	}
	notes, err := care.ParseNotes(in.Notes)
	if err != nil {
		return care.Details{}, err
	}
	return care.Details{Products: products, AppliedOn: appliedOn, Method: method, Dosing: dosing, Notes: notes}, nil
}

type applicationWriter struct {
	users        UserRepository
	products     ProductRepository
	applications ApplicationRepository
}

func (w applicationWriter) prepare(ctx context.Context, ownerID uuid.UUID, input *ApplicationInput, at time.Time) (care.Details, time.Time, error) {
	details, err := input.details()
	if err != nil {
		return care.Details{}, time.Time{}, err
	}
	now, err := ownerNow(ctx, w.users, ownerID, at)
	if err != nil {
		return care.Details{}, time.Time{}, err
	}
	if err := checkVisibleProducts(ctx, w.products, ownerID, details.Products); err != nil {
		return care.Details{}, time.Time{}, err
	}
	return details, now, nil
}

func ownerNow(ctx context.Context, users UserRepository, ownerID uuid.UUID, at time.Time) (time.Time, error) {
	owner, err := users.FindByID(ctx, ownerID)
	if err != nil {
		return time.Time{}, err
	}
	return at.In(owner.Timezone().Location()), nil
}

func checkVisibleProduct(ctx context.Context, products ProductRepository, ownerID, productID uuid.UUID) error {
	p, err := products.FindByID(ctx, productID)
	switch {
	case errors.Is(err, product.ErrNotFound):
		return care.ErrInvalidProduct
	case err != nil:
		return err
	case !p.VisibleTo(ownerID):
		return care.ErrInvalidProduct
	}
	return nil
}

func findOwnApplication(ctx context.Context, applications ApplicationRepository, id, ownerID uuid.UUID) (*care.Application, error) {
	a, err := applications.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.OwnedBy(ownerID) {
		return nil, care.ErrNotFound
	}
	return a, nil
}

type applicationNames struct {
	products map[uuid.UUID]*product.Product
	species  map[uuid.UUID]string
	trees    map[uuid.UUID]string
	active   map[uuid.UUID][]uuid.UUID
	collator *collate.Collator
	all      []*tree.Tree
	byID     map[uuid.UUID]*species.Species
}

type applicationReader struct {
	species      SpeciesRepository
	products     ProductRepository
	trees        TreeRepository
	applications ApplicationRepository
}

func (r applicationReader) names(ctx context.Context, ownerID uuid.UUID, locale string) (*applicationNames, error) {
	products, err := r.products.FindVisible(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	all, err := r.species.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	trees, err := r.trees.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	names := &applicationNames{
		products: make(map[uuid.UUID]*product.Product, len(products)),
		species:  make(map[uuid.UUID]string, len(all)),
		trees:    make(map[uuid.UUID]string, len(trees)),
		active:   map[uuid.UUID][]uuid.UUID{},
		collator: collate.New(language.Make(locale), collate.IgnoreCase),
		all:      trees,
		byID:     make(map[uuid.UUID]*species.Species, len(all)),
	}
	for _, p := range products {
		names.products[p.ID()] = p
	}
	for _, s := range all {
		names.species[s.ID()] = speciesName(s, locale)
		names.byID[s.ID()] = s
	}
	for _, t := range trees {
		d := t.Details()
		names.trees[t.ID()] = d.Name.String()
		if d.Status == tree.Active {
			names.active[d.SpeciesID] = append(names.active[d.SpeciesID], t.ID())
		}
	}
	return names, nil
}

func speciesName(s *species.Species, locale string) string {
	return newSpeciesView(s, locale).Name
}

func (n *applicationNames) refs(ids []uuid.UUID, names map[uuid.UUID]string) []NamedRef {
	refs := make([]NamedRef, 0, len(ids))
	for _, id := range ids {
		if name, ok := names[id]; ok {
			refs = append(refs, NamedRef{ID: id, Name: name})
		}
	}
	slices.SortFunc(refs, func(a, b NamedRef) int { return n.collator.CompareString(a.Name, b.Name) })
	return refs
}

func (n *applicationNames) view(a *care.Application) ApplicationView {
	d := a.Details()
	v := ApplicationView{
		ID: a.ID(), AppliedOn: d.AppliedOn.String(), Products: n.productViews(d.Products), Method: d.Method.String(), Notes: d.Notes.String(),
		Species: n.refs(a.SpeciesIDs(), n.species), Trees: n.refs(a.TreeIDs(), n.trees), CaseID: a.CaseID(),
	}
	recipe, ok := d.Recipe()
	v.Recipe = n.recipeView(&recipe, ok)
	return v
}

func (n *applicationNames) productViews(products []care.ProductDose) ProductDoses {
	views := make(ProductDoses, 0, len(products))
	for _, p := range products {
		v := ProductDoseView{ID: p.ProductID, Dose: p.Dose.String()}
		if pr, ok := n.products[p.ProductID]; ok {
			pd := pr.Details()
			v.Name, v.Brand, v.Type = pd.Name.String(), pd.Brand.String(), pd.Type.String()
		}
		views = append(views, v)
	}
	return views
}

func targetTrees(trees []*tree.Tree, s *care.Schedule) (treeIDs, withTrees []uuid.UUID) {
	if !s.IsStep() {
		return activeTreesOf(trees, s.SpeciesIDs())
	}
	chosen := s.TreeIDs()
	for _, t := range trees {
		d := t.Details()
		if d.Status != tree.Active || !slices.Contains(chosen, t.ID()) {
			continue
		}
		treeIDs = append(treeIDs, t.ID())
		if !slices.Contains(withTrees, d.SpeciesID) {
			withTrees = append(withTrees, d.SpeciesID)
		}
	}
	return treeIDs, withTrees
}

func activeTreesOf(trees []*tree.Tree, speciesIDs []uuid.UUID) (treeIDs, withTrees []uuid.UUID) {
	for _, t := range trees {
		d := t.Details()
		if d.Status != tree.Active || !slices.Contains(speciesIDs, d.SpeciesID) {
			continue
		}
		treeIDs = append(treeIDs, t.ID())
		if !slices.Contains(withTrees, d.SpeciesID) {
			withTrees = append(withTrees, d.SpeciesID)
		}
	}
	return treeIDs, withTrees
}
