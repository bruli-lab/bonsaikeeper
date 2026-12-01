package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUpdateDosing_Handle(t *testing.T) {
	t.Parallel()
	valid := app.UpdateDosingCmd{UserID: uuid.New(), Dosing: app.DosingInput{WaterLitres: " 9,5 ", MixMl: "45"}, At: now}
	tests := []struct {
		name        string
		cmd         cqs.Command
		findErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "water that is not a number", cmd: app.UpdateDosingCmd{Dosing: app.DosingInput{WaterLitres: "ten", MixMl: "60"}}, expectedErr: care.ErrInvalidDosing},
		{name: "no mix", cmd: app.UpdateDosingCmd{Dosing: app.DosingInput{WaterLitres: "10", MixMl: "0"}}, expectedErr: care.ErrInvalidDosing},
		{name: "an unknown user", cmd: valid, findErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "a valid dosing", cmd: valid},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()
			users := &UserRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return u, tt.findErr },
				UpdateFunc:   func(context.Context, *user.User) error { return nil },
			}

			_, err := app.NewUpdateDosing(users, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, users.UpdateCalls())
				return
			}
			require.NoError(t, err)
			updated := users.UpdateCalls()[0].U
			require.InDelta(t, 9.5, updated.Dosing().WaterLitres(), 1e-9)
			require.InDelta(t, 45.0, updated.Dosing().MixMl(), 1e-9)
			require.Equal(t, now, updated.UpdatedAt())
		})
	}
}
