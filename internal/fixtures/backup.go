package fixtures

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

type BackupBuilder struct {
	OwnerID       *uuid.UUID
	Destination   *backup.Destination
	SealedSecret  *[]byte
	Frequency     *backup.Frequency
	RunAt         *string
	ScheduledFrom *time.Time
	Status        *backup.Status
}

func (b BackupBuilder) Build() *backup.Backup {
	return backup.Restore(&backup.Data{
		OwnerID: setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		Settings: backup.Settings{
			Destination: setData(backup.Destination{
				Endpoint: "https://s3.example.com", Region: "us-east-1", Bucket: "bonsai-copy", Folder: "bonsai-keeper", AccessKey: "key",
			}, b.Destination),
			SealedSecret: setData([]byte("sealed"), b.SealedSecret),
			Frequency:    setData(backup.Weekly, b.Frequency),
			RunAt:        must(user.ParseReminderTime(setData(backup.DefaultTime, b.RunAt))),
		},
		ScheduledFrom: setData(CreatedAt, b.ScheduledFrom),
		Status:        setData(backup.Status{}, b.Status),
	})
}
