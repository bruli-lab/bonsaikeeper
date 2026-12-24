package listener

import (
	"context"

	"github.com/google/uuid"
)

//go:generate go tool moq -out reminder_publisher_mock_test.go -pkg listener_test . ReminderPublisher

type Reminder struct {
	OwnerID       uuid.UUID
	Topic         string
	Title         string
	Body          string
	Click         string
	ScheduleID    uuid.UUID
	PlannedWorkID uuid.UUID
	MemoID        uuid.UUID
	PlanID        uuid.UUID
	OpenLabel     string
}

type ReminderPublisher interface {
	PublishReminder(ctx context.Context, r *Reminder) error
}
