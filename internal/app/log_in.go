package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	LogInCmdName = "log_in"

	unknownEmailDecoyHash = "$argon2id$v=19$m=19456,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

type LogInCmd struct {
	Email    string
	Password string
	Token    session.Token
	At       time.Time
}

func (LogInCmd) Name() string {
	return LogInCmdName
}

type LogIn struct {
	users    UserRepository
	sessions SessionRepository
	hasher   PasswordHasher
	ttl      time.Duration
	tracer   trace.Tracer
}

func (l LogIn) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := l.tracer.Start(ctx, "LogIn")
	defer span.End()
	co, ok := cmd.(LogInCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(LogInCmdName, cmd.Name()))
	}
	u, err := l.authenticate(ctx, co.Email, co.Password)
	if err != nil {
		return nil, recordError(span, err)
	}
	s, err := session.New(co.Token, u.ID(), co.At, l.ttl)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = l.sessions.DeleteExpired(ctx, co.At); err != nil {
		return nil, recordError(span, fmt.Errorf("failed to delete expired sessions: %w", err))
	}
	if err = l.sessions.Add(ctx, s); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "user logged in")
	return nil, nil
}

func (l LogIn) authenticate(ctx context.Context, rawEmail, rawPassword string) (*user.User, error) {
	password, err := user.ParsePassword(rawPassword)
	if err != nil {
		return nil, user.ErrInvalidCredentials
	}
	email, err := user.ParseEmail(rawEmail)
	if err != nil {
		return nil, l.reject(ctx, password)
	}
	u, err := l.users.FindByEmail(ctx, email)
	switch {
	case errors.Is(err, user.ErrNotFound):
		return nil, l.reject(ctx, password)
	case err != nil:
		return nil, err
	}
	if err := l.hasher.Verify(ctx, password, u.PasswordHash()); err != nil {
		return nil, err
	}
	return u, nil
}

func (l LogIn) reject(ctx context.Context, password user.Password) error {
	if err := l.hasher.Verify(ctx, password, unknownEmailDecoyHash); err != nil && !errors.Is(err, user.ErrInvalidCredentials) {
		return err
	}
	return user.ErrInvalidCredentials
}

func NewLogIn(users UserRepository, sessions SessionRepository, hasher PasswordHasher, ttl time.Duration, tracer trace.Tracer) *LogIn {
	return &LogIn{users: users, sessions: sessions, hasher: hasher, ttl: ttl, tracer: tracer}
}
