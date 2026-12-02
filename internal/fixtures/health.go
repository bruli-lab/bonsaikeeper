package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/google/uuid"
)

var (
	DefaultCaseID    = uuid.MustParse("5d0e1f2a-3b4c-4d5e-8f6a-7b8c9d0e1f2a")
	DefaultProblemID = uuid.MustParse("4c9d0e1f-2a3b-4c4d-9e5f-6a7b8c9d0e1f")
)

type ProblemBuilder struct {
	ID      *uuid.UUID
	OwnerID *uuid.UUID
	Catalan *string
	English *string
	Kind    *health.Kind
	Signs   *string
	Advice  *string
}

func (b ProblemBuilder) Details() health.ProblemDetails {
	signs := must(health.ParseText(setData("White powder on the leaves.", b.Signs), health.MaxSignsLength, health.ErrInvalidSigns))
	advice := must(health.ParseText(setData("Sulphur or Duaxo.", b.Advice), health.MaxAdviceLength, health.ErrInvalidAdvice))
	return health.ProblemDetails{
		Names: health.Names{
			Catalan: must(health.ParseName(setData("Oïdi", b.Catalan))),
			English: must(health.ParseName(setData("Powdery mildew", b.English))),
		},
		Kind:   setData(health.Fungus, b.Kind),
		Signs:  health.Texts{Catalan: signs, English: signs},
		Advice: health.Texts{Catalan: advice, English: advice},
	}
}

func (b ProblemBuilder) Build() *health.Problem {
	details := b.Details()
	return health.RestoreProblem(setData(DefaultProblemID, b.ID), setData(uuid.Nil, b.OwnerID), &details, CreatedAt, CreatedAt)
}

type CaseBuilder struct {
	ID        *uuid.UUID
	OwnerID   *uuid.UUID
	Trees     *[]health.CaseTree
	NoticedOn *string
	Symptoms  *string
	Parts     *[]string
	Diagnosis *health.Diagnosis
	ClosedOn  *string
	Lessons   *string
}

func (b CaseBuilder) Build() *health.Case {
	var closedOn health.Date
	if b.ClosedOn != nil {
		closedOn = must(health.ParseDate(*b.ClosedOn))
	}
	return health.RestoreCase(&health.CaseData{
		ID:      setData(DefaultCaseID, b.ID),
		OwnerID: setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		Trees:   setData([]health.CaseTree{{TreeID: uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a")}}, b.Trees),
		Details: health.CaseDetails{
			NoticedOn: must(health.ParseDate(setData("2026-11-28", b.NoticedOn))),
			Symptoms:  must(health.ParseText(setData("White powder on the new leaves.", b.Symptoms), health.MaxSymptomsLength, health.ErrInvalidSymptoms)),
			Parts:     must(health.ParseParts(setData([]string{"leaves"}, b.Parts))),
		},
		Diagnosis: setData(health.Diagnosis{Kind: health.Fungus, ProblemID: DefaultProblemID, Certainty: health.Suspected}, b.Diagnosis),
		ClosedOn:  closedOn,
		Lessons:   must(health.ParseText(setData("", b.Lessons), health.MaxLessonsLength, health.ErrInvalidLessons)),
		CreatedAt: CreatedAt,
		UpdatedAt: CreatedAt,
	})
}
