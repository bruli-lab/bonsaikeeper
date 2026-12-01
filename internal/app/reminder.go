package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
)

const ReminderDueEventName = "reminder_due"

type ReminderDue struct {
	event.BasicEvent
	OwnerID  uuid.UUID
	Topic    string
	Locale   string
	Repeated bool
	Slot     time.Time
	Schedule ScheduleView
}

type reminderClock struct {
	users UserRepository
	cache map[uuid.UUID]*user.User
}

func (c *reminderClock) owner(ctx context.Context, id uuid.UUID) (*user.User, error) {
	if u, found := c.cache[id]; found {
		return u, nil
	}
	u, err := c.users.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c.cache[id] = u
	return u, nil
}

type reminderSlot struct {
	owner    *user.User
	at       time.Time
	repeated bool
	due      bool
}

func (c *reminderClock) slot(ctx context.Context, s *care.Schedule, now time.Time) (reminderSlot, error) {
	owner, err := c.owner(ctx, s.OwnerID())
	if err != nil {
		return reminderSlot{}, err
	}
	reminders := owner.Reminders()
	if !reminders.Enabled() {
		return reminderSlot{owner: owner}, nil
	}
	at, repeated, due := s.ReminderSlot(now.In(owner.Timezone().Location()), reminders.At().Offset())
	return reminderSlot{owner: owner, at: at, repeated: repeated, due: due}, nil
}

func newReminderClock(users UserRepository) *reminderClock {
	return &reminderClock{users: users, cache: map[uuid.UUID]*user.User{}}
}
