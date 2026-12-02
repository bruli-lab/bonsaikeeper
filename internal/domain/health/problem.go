package health

import (
	"time"

	"github.com/google/uuid"
)

type Names struct {
	Catalan Name
	English Name
}

func (n Names) For(locale string) string {
	if locale == "ca" {
		return n.Catalan.String()
	}
	return n.English.String()
}

type Texts struct {
	Catalan Text
	English Text
}

func (t Texts) For(locale string) string {
	if locale == "ca" {
		return t.Catalan.String()
	}
	return t.English.String()
}

type ProblemDetails struct {
	Names  Names
	Kind   Kind
	Signs  Texts
	Advice Texts
}

func (d *ProblemDetails) validate() error {
	if d.Names.Catalan.String() == "" || d.Names.English.String() == "" {
		return ErrInvalidProblemName
	}
	if d.Kind == Unknown {
		return ErrInvalidKind
	}
	_, err := ParseKind(d.Kind.String())
	return err
}

type Problem struct {
	id        uuid.UUID
	ownerID   uuid.UUID
	details   ProblemDetails
	createdAt time.Time
	updatedAt time.Time
}

func NewCatalogProblem(id uuid.UUID, details *ProblemDetails, now time.Time) (*Problem, error) {
	return newProblem(id, uuid.Nil, details, now)
}

func NewPrivateProblem(id, ownerID uuid.UUID, details *ProblemDetails, now time.Time) (*Problem, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	return newProblem(id, ownerID, details, now)
}

func newProblem(id, ownerID uuid.UUID, details *ProblemDetails, now time.Time) (*Problem, error) {
	if err := details.validate(); err != nil {
		return nil, err
	}
	return &Problem{id: id, ownerID: ownerID, details: *details, createdAt: now, updatedAt: now}, nil
}

func RestoreProblem(id, ownerID uuid.UUID, details *ProblemDetails, createdAt, updatedAt time.Time) *Problem {
	return &Problem{id: id, ownerID: ownerID, details: *details, createdAt: createdAt, updatedAt: updatedAt}
}

func (p *Problem) ID() uuid.UUID { return p.id }

func (p *Problem) OwnerID() uuid.UUID { return p.ownerID }

func (p *Problem) IsCatalog() bool { return p.ownerID == uuid.Nil }

func (p *Problem) VisibleTo(userID uuid.UUID) bool { return p.IsCatalog() || p.ownerID == userID }

func (p *Problem) EditableBy(userID uuid.UUID, isAdmin bool) bool {
	if p.IsCatalog() {
		return isAdmin
	}
	return p.ownerID == userID
}

func (p *Problem) Details() ProblemDetails { return p.details }

func (p *Problem) CreatedAt() time.Time { return p.createdAt }

func (p *Problem) UpdatedAt() time.Time { return p.updatedAt }

func (p *Problem) Update(details *ProblemDetails, now time.Time) error {
	if err := details.validate(); err != nil {
		return err
	}
	p.details = *details
	p.updatedAt = now
	return nil
}
