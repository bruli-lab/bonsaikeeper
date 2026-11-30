package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

//go:generate go tool moq -out repositories_mock_test.go -pkg app_test . UserRepository SessionRepository PasswordHasher

type UserRepository interface {
	Count(ctx context.Context) (int, error)
	FindByID(ctx context.Context, id uuid.UUID) (*user.User, error)
	FindByEmail(ctx context.Context, email user.Email) (*user.User, error)
	Add(ctx context.Context, u *user.User) error
	AddFirst(ctx context.Context, u *user.User) error
	Update(ctx context.Context, u *user.User) error
}

type SessionRepository interface {
	Add(ctx context.Context, s *session.Session) error
	FindByTokenHash(ctx context.Context, tokenHash string) (*session.Session, error)
	Delete(ctx context.Context, tokenHash string) error
	DeleteOthers(ctx context.Context, userID uuid.UUID, keepTokenHash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

type PasswordHasher interface {
	Hash(ctx context.Context, password user.Password) (string, error)
	Verify(ctx context.Context, password user.Password, hash string) error
}
