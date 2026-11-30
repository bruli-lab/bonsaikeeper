package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ChangePasswordCmdName = "change_password"

type ChangePasswordCmd struct {
	UserID          uuid.UUID
	CurrentPassword string
	NewPassword     string
	KeepToken       session.Token
	At              time.Time
}

func (ChangePasswordCmd) Name() string {
	return ChangePasswordCmdName
}

type ChangePassword struct {
	users    UserRepository
	sessions SessionRepository
	hasher   PasswordHasher
	tracer   trace.Tracer
}

func (c ChangePassword) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "ChangePassword")
	defer span.End()
	co, ok := cmd.(ChangePasswordCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(ChangePasswordCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.UserID.String()))
	current, err := user.ParsePassword(co.CurrentPassword)
	if err != nil {
		return nil, recordError(span, user.ErrInvalidCredentials)
	}
	next, err := user.ParsePassword(co.NewPassword)
	if err != nil {
		return nil, recordError(span, err)
	}
	found, err := c.users.FindByID(ctx, co.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.hasher.Verify(ctx, current, found.PasswordHash()); err != nil {
		return nil, recordError(span, err)
	}
	hash, err := c.hasher.Hash(ctx, next)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to hash password: %w", err))
	}
	if err = found.ChangePassword(hash, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = c.users.Update(ctx, found); err != nil {
		return nil, recordError(span, err)
	}
	if err = c.sessions.DeleteOthers(ctx, found.ID(), co.KeepToken.Hash()); err != nil {
		return nil, recordError(span, fmt.Errorf("failed to close the other sessions: %w", err))
	}
	span.SetStatus(codes.Ok, "password changed")
	return nil, nil
}

func NewChangePassword(users UserRepository, sessions SessionRepository, hasher PasswordHasher, tracer trace.Tracer) *ChangePassword {
	return &ChangePassword{users: users, sessions: sessions, hasher: hasher, tracer: tracer}
}
