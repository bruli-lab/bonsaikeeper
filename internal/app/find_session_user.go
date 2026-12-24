package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindSessionUserQueryName = "find_session_user"

var ErrUnauthenticated = errors.New("unauthenticated")

type FindSessionUserQuery struct {
	Token session.Token
	Now   time.Time
}

func (FindSessionUserQuery) Name() string {
	return FindSessionUserQueryName
}

type UserView struct {
	ID              uuid.UUID
	Email           string
	Name            string
	Timezone        string
	IsAdmin         bool
	NtfyTopic       string
	RemindersAt     string
	DosingWater     float64
	DosingMix       float64
	AlertThresholds alert.Thresholds
}

type FindSessionUser struct {
	users    UserRepository
	sessions SessionRepository
	tracer   trace.Tracer
}

func (f FindSessionUser) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindSessionUser")
	defer span.End()
	q, ok := query.(FindSessionUserQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindSessionUserQueryName, query.Name()))
	}
	s, err := f.sessions.FindByTokenHash(ctx, q.Token.Hash())
	switch {
	case errors.Is(err, session.ErrNotFound):
		return nil, ErrUnauthenticated
	case err != nil:
		return nil, recordError(span, err)
	case s.IsExpired(q.Now):
		return nil, ErrUnauthenticated
	}
	u, err := f.users.FindByID(ctx, s.UserID())
	switch {
	case errors.Is(err, user.ErrNotFound):
		return nil, ErrUnauthenticated
	case err != nil:
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "session user found")
	return UserView{
		ID: u.ID(), Email: u.Email().String(), Name: u.Name().String(), Timezone: u.Timezone().String(), IsAdmin: u.IsAdmin(),
		NtfyTopic: u.Reminders().Topic(), RemindersAt: u.Reminders().At().String(), DosingWater: u.Dosing().WaterLitres(), DosingMix: u.Dosing().MixMl(),
		AlertThresholds: u.AlertThresholds(),
	}, nil
}

func NewFindSessionUser(users UserRepository, sessions SessionRepository, tracer trace.Tracer) *FindSessionUser {
	return &FindSessionUser{users: users, sessions: sessions, tracer: tracer}
}
