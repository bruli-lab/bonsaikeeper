package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SuggestDiagnosisCmdName = "suggest_diagnosis"

type SuggestDiagnosisCmd struct {
	CaseID  uuid.UUID
	OwnerID uuid.UUID
	Locale  string
	Context string
	At      time.Time
}

func (SuggestDiagnosisCmd) Name() string {
	return SuggestDiagnosisCmdName
}

type SuggestDiagnosis struct {
	users       UserRepository
	species     SpeciesRepository
	trees       TreeRepository
	problems    ProblemRepository
	cases       CaseRepository
	photos      PhotoRepository
	storage     PhotoStorage
	suggestions DiagnosisSuggestionRepository
	advisor     DiagnosisAdvisor
	dailyLimit  int
	tracer      trace.Tracer
}

func (s *SuggestDiagnosis) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := s.tracer.Start(ctx, "SuggestDiagnosis")
	defer span.End()
	co, ok := cmd.(SuggestDiagnosisCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SuggestDiagnosisCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("case.id", co.CaseID.String()), attribute.String("user.id", co.OwnerID.String()))
	if s.advisor == nil {
		return nil, recordError(span, health.ErrSuggestionDisabled)
	}
	c, err := findOwnCase(ctx, s.cases, co.CaseID, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !c.IsOpen() {
		return nil, recordError(span, health.ErrCaseClosed)
	}
	photos, err := s.photos.FindByCase(ctx, c.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	if len(photos) == 0 {
		return nil, recordError(span, health.ErrNoCasePhotos)
	}
	now, err := ownerNow(ctx, s.users, co.OwnerID, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = s.checkLimit(ctx, co.OwnerID, now); err != nil {
		return nil, recordError(span, err)
	}
	d, err := s.prepare(ctx, c, photos, co.Locale, co.Context, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	req := d.req
	span.SetAttributes(attribute.Int("diagnosis.photos", len(req.Photos)), attribute.Int("diagnosis.problems", len(req.Problems)))
	advice, err := s.advisor.Suggest(ctx, req)
	if err != nil {
		return nil, recordError(span, err)
	}
	suggestion := health.NewSuggestion(c, d.fingerprint, advice.Model, advice.Candidates, d.known, co.At)
	suggestion.Inherit(d.previous)
	if err = suggestion.AddContext(d.req.Context); err != nil {
		return nil, recordError(span, err)
	}
	if err = s.suggestions.Save(ctx, suggestion); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("diagnosis.candidates", len(suggestion.Candidates())))
	span.SetStatus(codes.Ok, "diagnosis suggested")
	return nil, nil
}

type suggestionDraft struct {
	req         *DiagnosisRequest
	known       func(uuid.UUID) bool
	fingerprint string
	previous    *health.Suggestion
}

func (s *SuggestDiagnosis) prepare(ctx context.Context, c *health.Case, photos []*photo.Photo, locale, rawNote string, now time.Time) (*suggestionDraft, error) {
	note, err := health.ParseSuggestionContext(rawNote)
	if err != nil {
		return nil, err
	}
	if len(photos) > health.MaxSuggestionPhotos {
		photos = photos[:health.MaxSuggestionPhotos]
	}
	ids := make([]uuid.UUID, 0, len(photos))
	for _, p := range photos {
		ids = append(ids, p.ID())
	}
	d := &suggestionDraft{fingerprint: health.SuggestionFingerprint(c, ids)}
	d.previous, err = s.suggestions.FindByCase(ctx, c.ID())
	switch {
	case errors.Is(err, health.ErrSuggestionNotFound):
		d.previous = nil
	case err != nil:
		return nil, err
	}
	if d.previous != nil && d.previous.Answers(d.fingerprint, note) {
		return nil, health.ErrSuggestionUpToDate
	}
	if d.req, d.known, err = s.request(ctx, c, locale, now); err != nil {
		return nil, err
	}
	d.req.Context = note
	if d.previous != nil {
		d.req.RuledOut = d.previous.Dismissed()
	}
	for _, p := range photos {
		data, err := s.readMedium(ctx, p)
		if err != nil {
			return nil, err
		}
		d.req.Photos = append(d.req.Photos, DiagnosisPhoto{TakenOn: p.TakenOn().String(), JPEG: data})
	}
	return d, nil
}

func (s *SuggestDiagnosis) checkLimit(ctx context.Context, ownerID uuid.UUID, now time.Time) error {
	if s.dailyLimit <= 0 {
		return nil
	}
	since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	count, err := s.suggestions.CountSince(ctx, ownerID, since)
	if err != nil {
		return err
	}
	if count >= s.dailyLimit {
		return health.ErrSuggestionLimit
	}
	return nil
}

func (s *SuggestDiagnosis) request(ctx context.Context, c *health.Case, locale string, now time.Time) (*DiagnosisRequest, func(uuid.UUID) bool, error) {
	d := c.Data()
	today := health.DateOf(now)
	req := &DiagnosisRequest{
		Locale: locale, Month: now.Month(), DaysSince: d.Details.NoticedOn.DaysUntil(today), Symptoms: d.Details.Symptoms.String(),
	}
	for _, p := range d.Details.Parts.List() {
		req.Parts = append(req.Parts, p.String())
	}
	allSpecies, err := s.species.FindAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	trees, err := s.trees.FindByOwner(ctx, c.OwnerID())
	if err != nil {
		return nil, nil, err
	}
	for _, t := range trees {
		if !c.Includes(t.ID()) {
			continue
		}
		speciesID := t.Details().SpeciesID
		for _, sp := range allSpecies {
			if sp.ID() == speciesID {
				req.Trees = append(req.Trees, DiagnosisTree{
					ScientificName: sp.Details().ScientificName.String(), SpeciesName: speciesName(sp, locale),
				})
			}
		}
	}
	problems, err := s.problems.FindVisible(ctx, c.OwnerID())
	if err != nil {
		return nil, nil, err
	}
	slices.SortFunc(problems, func(a, b *health.Problem) int { return cmp.Compare(a.ID().String(), b.ID().String()) })
	known := make(map[uuid.UUID]bool, len(problems))
	for _, p := range problems {
		if !p.VisibleTo(c.OwnerID()) {
			continue
		}
		pd := p.Details()
		known[p.ID()] = true
		req.Problems = append(req.Problems, DiagnosisProblem{
			ID: p.ID(), Name: pd.Names.For(locale), Kind: pd.Kind.String(), Signs: pd.Signs.For(locale),
		})
	}
	return req, func(id uuid.UUID) bool { return known[id] }, nil
}

func (s *SuggestDiagnosis) readMedium(ctx context.Context, p *photo.Photo) ([]byte, error) {
	body, err := s.storage.Get(ctx, p.ID(), photo.Medium)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, photo.MaxBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to read photo %s: %w", p.ID(), err)
	}
	return data, nil
}

type SuggestDiagnosisDeps struct {
	Users       UserRepository
	Species     SpeciesRepository
	Trees       TreeRepository
	Problems    ProblemRepository
	Cases       CaseRepository
	Photos      PhotoRepository
	Storage     PhotoStorage
	Suggestions DiagnosisSuggestionRepository
	Advisor     DiagnosisAdvisor
	DailyLimit  int
}

func NewSuggestDiagnosis(deps *SuggestDiagnosisDeps, tracer trace.Tracer) *SuggestDiagnosis {
	return &SuggestDiagnosis{
		users: deps.Users, species: deps.Species, trees: deps.Trees, problems: deps.Problems, cases: deps.Cases, photos: deps.Photos,
		storage: deps.Storage, suggestions: deps.Suggestions, advisor: deps.Advisor, dailyLimit: deps.DailyLimit, tracer: tracer,
	}
}
