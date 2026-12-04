package listener

import (
	"context"

	"github.com/google/uuid"
)

//go:generate go tool moq -out reminder_publisher_mock_test.go -pkg listener_test . ReminderPublisher

type Reminder struct {
	Topic         string
	Title         string
	Body          string
	Click         string
	ScheduleID    uuid.UUID
	PlannedWorkID uuid.UUID
	OwnerID       uuid.UUID
	DueOn         string
	DoneLabel     string
	PostponeLabel string
	OpenLabel     string
}

type ReminderPublisher interface {
	PublishReminder(ctx context.Context, r *Reminder) error
}
