package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRecordReminderFailure_Handle(t *testing.T) {
	t.Parallel()
	cmd := app.RecordReminderFailureCmd{OwnerID: careOwnerID, Topic: "bonsai-pau", Reason: alert.Rejected, At: now}
	tests := []struct {
		name        string
		cmd         cqs.Command
		writeErr    error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a failing write", cmd: cmd, writeErr: errTest, expectedErr: errTest},
		{name: "a reminder that ntfy rejects", cmd: cmd},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			failures := &ReminderFailureRepositoryMock{
				RecordFunc: func(context.Context, uuid.UUID, string, alert.FailureReason, time.Time) error { return tt.writeErr },
			}

			events, err := app.NewRecordReminderFailure(failures, tracer()).Handle(t.Context(), tt.cmd)

			require.Empty(t, events)
			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, failures.RecordCalls(), 1)
			call := failures.RecordCalls()[0]
			require.Equal(t, careOwnerID, call.OwnerID)
			require.Equal(t, "bonsai-pau", call.Topic)
			require.Equal(t, alert.Rejected, call.Reason)
			require.Equal(t, now, call.At)
		})
	}
}

func TestClearReminderFailure_Handle(t *testing.T) {
	t.Parallel()
	cmd := app.ClearReminderFailureCmd{OwnerID: careOwnerID}
	tests := []struct {
		name        string
		cmd         cqs.Command
		writeErr    error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a failing write", cmd: cmd, writeErr: errTest, expectedErr: errTest},
		{name: "a reminder that was sent", cmd: cmd},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			failures := &ReminderFailureRepositoryMock{ClearFunc: func(context.Context, uuid.UUID) error { return tt.writeErr }}

			events, err := app.NewClearReminderFailure(failures, tracer()).Handle(t.Context(), tt.cmd)

			require.Empty(t, events)
			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, failures.ClearCalls(), 1)
			require.Equal(t, careOwnerID, failures.ClearCalls()[0].OwnerID)
		})
	}
}
