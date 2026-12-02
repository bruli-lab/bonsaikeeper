package health

import (
	"time"

	"github.com/google/uuid"
)

type ObservationData struct {
	ID        uuid.UUID
	CaseID    uuid.UUID
	On        Date
	Trend     Trend
	Notes     Text
	Diagnosis Diagnosis
	CreatedAt time.Time
}

type Observation struct {
	data ObservationData
}

func NewObservation(id uuid.UUID, c *Case, on Date, trend Trend, notes Text, today Date, now time.Time) (*Observation, error) {
	if trend == NoTrend && notes.IsEmpty() {
		return nil, ErrEmptyObservation
	}
	if _, err := ParseTrend(trend.String()); err != nil {
		return nil, err
	}
	return newObservation(&ObservationData{ID: id, CaseID: c.ID(), On: on, Trend: trend, Notes: notes, CreatedAt: now}, c, today)
}

func NewDiagnosisObservation(id uuid.UUID, c *Case, on, today Date, now time.Time) (*Observation, error) {
	return newObservation(&ObservationData{ID: id, CaseID: c.ID(), On: on, Diagnosis: c.Diagnosis(), CreatedAt: now}, c, today)
}

func newObservation(data *ObservationData, c *Case, today Date) (*Observation, error) {
	if !c.IsOpen() {
		return nil, ErrCaseClosed
	}
	if data.On.IsZero() || data.On.After(today) || data.On.Before(c.NoticedOn()) {
		return nil, ErrInvalidObservedOn
	}
	return &Observation{data: *data}, nil
}

func RestoreObservation(data *ObservationData) *Observation {
	return &Observation{data: *data}
}

func (o *Observation) ID() uuid.UUID { return o.data.ID }

func (o *Observation) CaseID() uuid.UUID { return o.data.CaseID }

func (o *Observation) Data() ObservationData { return o.data }

func (o *Observation) IsDiagnosis() bool { return !o.data.Diagnosis.IsZero() }
