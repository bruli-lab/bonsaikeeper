package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const validPassword = "a-very-long-password"

var (
	errTest = errors.New("test error")
	now     = time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)
	tooLong = strings.Repeat("x", 129)
)

type otherCmd struct{}

func (otherCmd) Name() string { return "other" }

var _ cqs.Command = otherCmd{}

type otherQuery struct{}

func (otherQuery) Name() string { return "other" }

func tracer() trace.Tracer {
	return noop.NewTracerProvider().Tracer("test")
}

func mustToken() session.Token {
	token, err := session.GenerateToken()
	if err != nil {
		panic(err)
	}
	return token
}

func hasher(verifyErr error) *PasswordHasherMock {
	return &PasswordHasherMock{
		HashFunc:   func(context.Context, user.Password) (string, error) { return "new-hash", nil },
		VerifyFunc: func(context.Context, user.Password, string) error { return verifyErr },
	}
}

func requireError(t *testing.T, expected, err error) {
	t.Helper()
	var invalidCommand cqs.InvalidCommandError
	var invalidQuery cqs.InvalidQueryError
	if errors.As(expected, &invalidCommand) || errors.As(expected, &invalidQuery) {
		require.IsType(t, expected, err)
		return
	}
	require.ErrorIs(t, err, expected)
}
