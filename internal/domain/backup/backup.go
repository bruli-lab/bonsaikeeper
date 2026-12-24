package backup

import (
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

const RetryAfter = time.Hour

type Frequency string

const (
	Manual      Frequency = "manual"
	Daily       Frequency = "daily"
	Weekly      Frequency = "weekly"
	Biweekly    Frequency = "biweekly"
	Monthly     Frequency = "monthly"
	Quarterly   Frequency = "quarterly"
	DefaultTime           = "03:00"
)

var Frequencies = []Frequency{Manual, Daily, Weekly, Biweekly, Monthly, Quarterly}

func ParseFrequency(value string) (Frequency, error) {
	f := Frequency(value)
	if !slices.Contains(Frequencies, f) {
		return "", ErrInvalidFrequency
	}
	return f, nil
}

func (f Frequency) String() string { return string(f) }

func (f Frequency) after(day time.Time) time.Time {
	switch f {
	case Daily:
		return day.AddDate(0, 0, 1)
	case Weekly:
		return day.AddDate(0, 0, 7)
	case Biweekly:
		return day.AddDate(0, 0, 14)
	case Monthly:
		return care.AddMonths(day, 1)
	default:
		return care.AddMonths(day, 3)
	}
}

type Settings struct {
	Destination  Destination
	SealedSecret []byte
	Frequency    Frequency
	RunAt        user.ReminderTime
}

type Copied struct {
	Photos  int
	Missing int
	Bytes   int64
}

type Status struct {
	RequestedAt time.Time
	StartedAt   time.Time
	AttemptedAt time.Time
	SucceededAt time.Time
	FailedSince time.Time
	Reason      Reason
	Copied      Copied
}

type Data struct {
	OwnerID       uuid.UUID
	Settings      Settings
	ScheduledFrom time.Time
	Status        Status
}

type Backup struct {
	data  Data
	moved bool
}

func New(ownerID uuid.UUID, settings *Settings, now time.Time) (*Backup, error) {
	if len(settings.SealedSecret) == 0 {
		return nil, ErrInvalidSecret
	}
	return &Backup{data: Data{OwnerID: ownerID, Settings: *settings, ScheduledFrom: now}}, nil
}

func Restore(data *Data) *Backup { return &Backup{data: *data} }

func (b *Backup) OwnerID() uuid.UUID { return b.data.OwnerID }

func (b *Backup) Settings() Settings { return b.data.Settings }

func (b *Backup) ScheduledFrom() time.Time { return b.data.ScheduledFrom }

func (b *Backup) Status() Status { return b.data.Status }

func (b *Backup) Moved() bool { return b.moved }

func (b *Backup) Update(settings *Settings, now time.Time) {
	previous := b.data.Settings
	next := *settings
	if len(next.SealedSecret) == 0 {
		next.SealedSecret = previous.SealedSecret
	}
	b.data.Settings = next
	b.data.Status.AttemptedAt = time.Time{}
	if !next.Destination.sameFolder(&previous.Destination) {
		b.moved, b.data.Status = true, Status{}
	}
	if b.moved || next.Frequency != previous.Frequency || next.RunAt != previous.RunAt {
		b.data.ScheduledFrom = now
	}
}

func (b *Backup) NextAt(loc *time.Location) time.Time {
	settings, status := &b.data.Settings, &b.data.Status
	if settings.Frequency == Manual {
		return time.Time{}
	}
	if status.SucceededAt.IsZero() {
		day := dayOf(b.data.ScheduledFrom, loc)
		if first := slot(day, settings.RunAt, loc); !first.Before(b.data.ScheduledFrom) {
			return first
		}
		return slot(day.AddDate(0, 0, 1), settings.RunAt, loc)
	}
	return slot(settings.Frequency.after(dayOf(status.SucceededAt, loc)), settings.RunAt, loc)
}

func (b *Backup) Due(now time.Time, loc *time.Location) bool {
	status := &b.data.Status
	switch {
	case !status.StartedAt.IsZero():
		return !now.Before(status.StartedAt.Add(RetryAfter))
	case !status.RequestedAt.IsZero():
		return true
	case b.data.Settings.Frequency == Manual:
		return false
	case !status.FailedSince.IsZero():
		return !now.Before(status.AttemptedAt.Add(RetryAfter))
	}
	return !now.Before(b.NextAt(loc))
}

func (b *Backup) Start(now time.Time) {
	b.data.Status.StartedAt, b.data.Status.RequestedAt = now, time.Time{}
}

func (b *Backup) Interrupt(now time.Time) {
	b.data.Status.StartedAt, b.data.Status.RequestedAt = time.Time{}, now
}

func (b *Backup) Succeed(copied Copied, now time.Time) {
	b.data.Status = Status{AttemptedAt: now, SucceededAt: now, Copied: copied}
}

func (b *Backup) Fail(reason Reason, now time.Time) (first bool) {
	status := &b.data.Status
	first = status.FailedSince.IsZero()
	if first {
		status.FailedSince = now
	}
	status.StartedAt, status.AttemptedAt, status.Reason = time.Time{}, now, reason
	return first
}

func dayOf(at time.Time, loc *time.Location) time.Time {
	y, m, d := at.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func slot(day time.Time, at user.ReminderTime, loc *time.Location) time.Time {
	seconds := int(at.Offset() / time.Second)
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, seconds, 0, loc)
}
