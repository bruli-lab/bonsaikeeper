package user

import (
	"fmt"
	"regexp"
	"time"
)

const defaultReminderTime = 9 * time.Hour

var topicPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type ReminderTime struct {
	offset time.Duration
}

func ParseReminderTime(value string) (ReminderTime, error) {
	for _, layout := range []string{"15:04", "15:04:05"} {
		t, err := time.Parse(layout, value)
		if err == nil {
			return ReminderTime{offset: time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second}, nil
		}
	}
	return ReminderTime{}, ErrInvalidReminderTime
}

func DefaultReminderTime() ReminderTime { return ReminderTime{offset: defaultReminderTime} }

func (t ReminderTime) Offset() time.Duration { return t.offset }

func (t ReminderTime) String() string {
	h, m, s := int(t.offset/time.Hour), int(t.offset%time.Hour/time.Minute), int(t.offset%time.Minute/time.Second)
	if s != 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}

type Reminders struct {
	topic  string
	at     ReminderTime
	locale string
}

func NewReminders(topic string, at ReminderTime, locale string) (Reminders, error) {
	if topic != "" && !topicPattern.MatchString(topic) {
		return Reminders{}, ErrInvalidTopic
	}
	return Reminders{topic: topic, at: at, locale: locale}, nil
}

func DefaultReminders() Reminders { return Reminders{at: DefaultReminderTime()} }

func (r Reminders) Topic() string { return r.topic }

func (r Reminders) At() ReminderTime { return r.at }

func (r Reminders) Locale() string { return r.locale }

func (r Reminders) Enabled() bool { return r.topic != "" }
