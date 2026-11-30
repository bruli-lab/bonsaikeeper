package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateUserCmdName = "create_user"

type CreateUserCmd struct {
	ID       uuid.UUID
	Email    string
	UserName string
	Password string
	Timezone string
	At       time.Time
}

func (CreateUserCmd) Name() string {
	return CreateUserCmdName
}

type CreateUser struct {
	users               UserRepository
	hasher              PasswordHasher
	registrationEnabled bool
	tracer              trace.Tracer
}

func (c CreateUser) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateUser", trace.WithAttributes(attribute.Bool("registration.enabled", c.registrationEnabled)))
	defer span.End()
	co, ok := cmd.(CreateUserCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateUserCmdName, cmd.Name()))
	}
	email, err := user.ParseEmail(co.Email)
	if err != nil {
		return nil, recordError(span, err)
	}
	name, err := user.ParseName(co.UserName)
	if err != nil {
		return nil, recordError(span, err)
	}
	password, err := user.ParsePassword(co.Password)
	if err != nil {
		return nil, recordError(span, err)
	}
	timezone, err := user.ParseTimezone(co.Timezone)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !c.registrationEnabled {
		if err = c.ensureFirst(ctx); err != nil {
			return nil, recordError(span, err)
		}
	}
	hash, err := c.hasher.Hash(ctx, password)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to hash password: %w", err))
	}
	u, err := user.New(co.ID, email, name, timezone, hash, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	add := c.users.AddFirst
	if c.registrationEnabled {
		add = c.users.Add
	}
	if err = add(ctx, u); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "user created")
	return nil, nil
}

func (c CreateUser) ensureFirst(ctx context.Context) error {
	count, err := c.users.Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return user.ErrRegistrationClosed
	}
	return nil
}

func NewCreateUser(users UserRepository, hasher PasswordHasher, registrationEnabled bool, tracer trace.Tracer) *CreateUser {
	return &CreateUser{users: users, hasher: hasher, registrationEnabled: registrationEnabled, tracer: tracer}
}
