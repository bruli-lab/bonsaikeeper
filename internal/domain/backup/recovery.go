package backup

import (
	"time"

	"github.com/google/uuid"
)

func ParseCopy(value string) (string, error) {
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return "", ErrCopyNotFound
	}
	return value, nil
}

type Recovered struct {
	Photos  int
	Missing int
	Total   int
}

type RecoveryData struct {
	OwnerID     uuid.UUID
	Copy        string
	RequestedAt time.Time
	StartedAt   time.Time
	LoadedAt    time.Time
	AttemptedAt time.Time
	FinishedAt  time.Time
	FailedSince time.Time
	Reason      Reason
	Recovered   Recovered
}

type Recovery struct{ data RecoveryData }

func NewRecovery(ownerID uuid.UUID, day string, now time.Time) (*Recovery, error) {
	parsed, err := ParseCopy(day)
	if err != nil {
		return nil, err
	}
	return &Recovery{data: RecoveryData{OwnerID: ownerID, Copy: parsed, RequestedAt: now}}, nil
}

func RestoreRecovery(data *RecoveryData) *Recovery { return &Recovery{data: *data} }

func (r *Recovery) Data() RecoveryData { return r.data }

func (r *Recovery) OwnerID() uuid.UUID { return r.data.OwnerID }

func (r *Recovery) Copy() string { return r.data.Copy }

func (r *Recovery) Loaded() bool { return !r.data.LoadedAt.IsZero() }

func (r *Recovery) Finished() bool { return !r.data.FinishedAt.IsZero() }

func (r *Recovery) Due(now time.Time) bool {
	switch {
	case r.Finished():
		return false
	case !r.data.StartedAt.IsZero():
		return !now.Before(r.data.StartedAt.Add(RetryAfter))
	case !r.data.RequestedAt.IsZero():
		return true
	}
	return r.Loaded() && !now.Before(r.data.AttemptedAt.Add(RetryAfter))
}

func (r *Recovery) Retry(now time.Time) {
	if !r.Finished() && r.data.StartedAt.IsZero() {
		r.data.RequestedAt = now
	}
}

func (r *Recovery) Start(now time.Time) {
	r.data.StartedAt, r.data.RequestedAt = now, time.Time{}
}

func (r *Recovery) Load(photos int, now time.Time) {
	r.data.LoadedAt, r.data.Recovered = now, Recovered{Total: photos}
}

func (r *Recovery) Progress(photos, missing int) {
	r.data.Recovered.Photos, r.data.Recovered.Missing = photos, missing
}

func (r *Recovery) Interrupt(now time.Time) {
	r.data.StartedAt, r.data.RequestedAt = time.Time{}, now
}

func (r *Recovery) Finish(now time.Time) {
	r.data.StartedAt, r.data.AttemptedAt, r.data.FinishedAt = time.Time{}, now, now
	r.data.FailedSince, r.data.Reason = time.Time{}, ""
}

func (r *Recovery) Fail(reason Reason, now time.Time) {
	if r.data.FailedSince.IsZero() {
		r.data.FailedSince = now
	}
	r.data.StartedAt, r.data.AttemptedAt, r.data.Reason = time.Time{}, now, reason
}
