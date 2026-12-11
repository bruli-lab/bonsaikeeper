package health

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	MaxCandidates        = 3
	MaxSuggestionPhotos  = 4
	MaxCandidateTextSize = 600
	MaxSuggestionContext = 1000
)

type Confidence string

const (
	LowConfidence    Confidence = "low"
	MediumConfidence Confidence = "medium"
	HighConfidence   Confidence = "high"
)

var Confidences = []Confidence{LowConfidence, MediumConfidence, HighConfidence}

func ParseConfidence(value string) (Confidence, error) {
	c := Confidence(value)
	if !slices.Contains(Confidences, c) {
		return "", ErrInvalidConfidence
	}
	return c, nil
}

func (c Confidence) String() string { return string(c) }

type Candidate struct {
	ProblemID  uuid.UUID
	Confidence Confidence
	Reason     string
	Check      string
}

type SuggestionData struct {
	CaseID      uuid.UUID
	OwnerID     uuid.UUID
	Fingerprint string
	Model       string
	Candidates  []Candidate
	Dismissed   []uuid.UUID
	Context     string
	CreatedAt   time.Time
}

type Suggestion struct {
	data SuggestionData
}

func NewSuggestion(c *Case, fingerprint, model string, candidates []Candidate, known func(uuid.UUID) bool, now time.Time) *Suggestion {
	kept := make([]Candidate, 0, MaxCandidates)
	for _, cand := range candidates {
		if len(kept) == MaxCandidates {
			break
		}
		if !known(cand.ProblemID) || slices.ContainsFunc(kept, func(k Candidate) bool { return k.ProblemID == cand.ProblemID }) {
			continue
		}
		confidence, err := ParseConfidence(cand.Confidence.String())
		if err != nil {
			continue
		}
		reason, okReason := parseText(cand.Reason, MaxCandidateTextSize)
		check, okCheck := parseText(cand.Check, MaxCandidateTextSize)
		if !okReason || !okCheck {
			continue
		}
		kept = append(kept, Candidate{ProblemID: cand.ProblemID, Confidence: confidence, Reason: reason, Check: check})
	}
	return &Suggestion{data: SuggestionData{
		CaseID: c.ID(), OwnerID: c.OwnerID(), Fingerprint: fingerprint, Model: model, Candidates: kept, CreatedAt: now,
	}}
}

func RestoreSuggestion(data *SuggestionData) *Suggestion {
	d := *data
	d.Candidates = slices.Clone(data.Candidates)
	d.Dismissed = slices.Clone(data.Dismissed)
	return &Suggestion{data: d}
}

func (s *Suggestion) Data() SuggestionData {
	d := s.data
	d.Candidates = slices.Clone(s.data.Candidates)
	d.Dismissed = slices.Clone(s.data.Dismissed)
	return d
}

func (s *Suggestion) Inherit(previous *Suggestion) {
	if previous == nil {
		return
	}
	s.data.Dismissed = slices.Clone(previous.data.Dismissed)
	s.data.Candidates = slices.DeleteFunc(s.data.Candidates, func(c Candidate) bool { return s.IsDismissed(c.ProblemID) })
}

func (s *Suggestion) Dismiss(problemID uuid.UUID) error {
	if s.IsDismissed(problemID) || !slices.ContainsFunc(s.data.Candidates, func(c Candidate) bool { return c.ProblemID == problemID }) {
		return ErrCandidateNotFound
	}
	s.data.Dismissed = append(s.data.Dismissed, problemID)
	return nil
}

func (s *Suggestion) IsDismissed(problemID uuid.UUID) bool {
	return slices.Contains(s.data.Dismissed, problemID)
}

func (s *Suggestion) Dismissed() []uuid.UUID { return slices.Clone(s.data.Dismissed) }

func ParseSuggestionContext(value string) (string, error) {
	context, ok := parseText(value, MaxSuggestionContext)
	if !ok {
		return "", ErrInvalidSuggestionContext
	}
	return context, nil
}

func (s *Suggestion) AddContext(value string) error {
	context, err := ParseSuggestionContext(value)
	if err != nil {
		return err
	}
	s.data.Context = context
	return nil
}

func (s *Suggestion) Context() string { return s.data.Context }

func (s *Suggestion) Answers(fingerprint, context string) bool {
	return s.Matches(fingerprint) && s.data.Context == context
}

func (s *Suggestion) CaseID() uuid.UUID { return s.data.CaseID }

func (s *Suggestion) Candidates() []Candidate { return slices.Clone(s.data.Candidates) }

func (s *Suggestion) Matches(fingerprint string) bool { return s.data.Fingerprint == fingerprint }

func SuggestionPhotos(ids []uuid.UUID) []uuid.UUID {
	if len(ids) > MaxSuggestionPhotos {
		ids = ids[:MaxSuggestionPhotos]
	}
	return slices.Clone(ids)
}

func SuggestionFingerprint(c *Case, photoIDs []uuid.UUID) string {
	d := c.Data()
	photos := make([]string, 0, len(photoIDs))
	for _, id := range photoIDs {
		photos = append(photos, id.String())
	}
	slices.Sort(photos)
	trees := make([]string, 0, len(d.Trees))
	for _, t := range d.Trees {
		trees = append(trees, t.TreeID.String())
	}
	slices.Sort(trees)
	parts := []string{
		"photos=" + strings.Join(photos, ","),
		"trees=" + strings.Join(trees, ","),
		"parts=" + strconv.Itoa(d.Details.Parts.Mask()),
		"symptoms=" + d.Details.Symptoms.String(),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}
