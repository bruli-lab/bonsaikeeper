package app

import (
	"context"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const LogOutCmdName = "log_out"

type LogOutCmd struct {
	Token session.Token
}

func (LogOutCmd) Name() string {
	return LogOutCmdName
}

type LogOut struct {
	sessions SessionRepository
	tracer   trace.Tracer
}

func (l LogOut) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := l.tracer.Start(ctx, "LogOut")
	defer span.End()
	co, ok := cmd.(LogOutCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(LogOutCmdName, cmd.Name()))
	}
	if err := l.sessions.Delete(ctx, co.Token.Hash()); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "user logged out")
	return nil, nil
}

func NewLogOut(sessions SessionRepository, tracer trace.Tracer) *LogOut {
	return &LogOut{sessions: sessions, tracer: tracer}
}
