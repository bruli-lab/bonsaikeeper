package app

import (
	"context"
	"errors"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

func requireAdmin(ctx context.Context, users UserRepository, userID uuid.UUID) error {
	u, err := users.FindByID(ctx, userID)
	switch {
	case errors.Is(err, user.ErrNotFound):
		return user.ErrForbidden
	case err != nil:
		return err
	case !u.IsAdmin():
		return user.ErrForbidden
	}
	return nil
}
