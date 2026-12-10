package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindCaseQueryName = "find_case"

type FindCaseQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Locale  string
	At      time.Time
}

func (FindCaseQuery) Name() string {
	return FindCaseQueryName
}

type FindCase struct {
	reader      caseReader
	photos      PhotoRepository
	suggestions DiagnosisSuggestionRepository
	tracer      trace.Tracer
}

func (f *FindCase) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindCase")
	defer span.End()
	q, ok := query.(FindCaseQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindCaseQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("case.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	c, err := findOwnCase(ctx, f.reader.cases, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := f.reader.names(ctx, q.OwnerID, q.Locale, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	observations, err := f.reader.cases.FindObservations(ctx, c.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	photos, err := f.photos.FindByCase(ctx, c.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	v := names.view(c)
	for _, o := range observations {
		v.Observations = append(v.Observations, names.observationView(o))
	}
	ids := make([]uuid.UUID, 0, len(photos))
	for _, p := range photos {
		v.Photos = append(v.Photos, newPhotoView(p, false))
		ids = append(ids, p.ID())
	}
	suggestion, err := f.suggestions.FindByCase(ctx, c.ID())
	switch {
	case errors.Is(err, health.ErrSuggestionNotFound):
	case err != nil:
		return nil, recordError(span, err)
	default:
		v.Suggestion = names.suggestionView(c, suggestion, health.SuggestionFingerprint(c, health.SuggestionPhotos(ids)))
	}
	span.SetStatus(codes.Ok, "case found")
	return v, nil
}

func NewFindCase(
	users UserRepository, species SpeciesRepository, trees TreeRepository, problems ProblemRepository, cases CaseRepository, photos PhotoRepository,
	suggestions DiagnosisSuggestionRepository, tracer trace.Tracer,
) *FindCase {
	return &FindCase{
		reader: caseReader{users: users, species: species, trees: trees, problems: problems, cases: cases}, photos: photos, suggestions: suggestions,
		tracer: tracer,
	}
}
