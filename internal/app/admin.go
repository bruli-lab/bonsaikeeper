package app

import (
	"context"
	"errors"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

func requireAdmin(ctx context.Context, users UserRepository, userID uuid.UUID) error {
	admin, err := isAdmin(ctx, users, userID)
	switch {
	case err != nil:
		return err
	case !admin:
		return user.ErrForbidden
	}
	return nil
}

func isAdmin(ctx context.Context, users UserRepository, userID uuid.UUID) (bool, error) {
	u, err := users.FindByID(ctx, userID)
	switch {
	case errors.Is(err, user.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return u.IsAdmin(), nil
}
