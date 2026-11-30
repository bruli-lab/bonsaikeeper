package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/argon2"
)

const (
	owaspMemoryKiB      = 19 * 1024
	owaspIterations     = 2
	owaspLanes          = 1
	hashLength          = 32
	maxConcurrentHashes = 2
)

var (
	errInvalidHashFormat     = errors.New("invalid password hash format")
	errInvalidHashSalt       = errors.New("invalid password hash salt")
	errInvalidHashValue      = errors.New("invalid password hash value")
	errInvalidHashParameters = errors.New("invalid password hash parameters")
)

type Argon2Hasher struct {
	concurrentHashSlots chan struct{}
	tracer              trace.Tracer
}

func NewArgon2Hasher(tracer trace.Tracer) *Argon2Hasher {
	return &Argon2Hasher{concurrentHashSlots: make(chan struct{}, maxConcurrentHashes), tracer: tracer}
}

func (h *Argon2Hasher) Hash(ctx context.Context, password user.Password) (string, error) {
	ctx, span := h.tracer.Start(ctx, "Argon2Hasher.Hash")
	defer span.End()
	if password.IsZero() {
		return "", recordError(span, user.ErrInvalidPassword)
	}
	release, err := h.acquireSlot(ctx)
	if err != nil {
		return "", recordError(span, err)
	}
	defer release()
	salt := make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return "", recordError(span, fmt.Errorf("failed to generate password salt: %w", err))
	}
	hash := argon2.IDKey(password.Bytes(), salt, owaspIterations, owaspMemoryKiB, owaspLanes, hashLength)
	if err = ctx.Err(); err != nil {
		return "", recordError(span, err)
	}
	span.SetStatus(codes.Ok, "password hashed")
	encoding := base64.RawStdEncoding
	return fmt.Sprintf(
		"$argon2id$v=%d$m=19456,t=2,p=1$%s$%s",
		argon2.Version,
		encoding.EncodeToString(salt),
		encoding.EncodeToString(hash),
	), nil
}

func (h *Argon2Hasher) Verify(ctx context.Context, password user.Password, encoded string) error {
	ctx, span := h.tracer.Start(ctx, "Argon2Hasher.Verify")
	defer span.End()
	if password.IsZero() {
		return user.ErrInvalidCredentials
	}
	stored, err := parseArgon2Hash(encoded)
	if err != nil {
		return recordError(span, err)
	}
	release, err := h.acquireSlot(ctx)
	if err != nil {
		return recordError(span, err)
	}
	defer release()
	actual := argon2.IDKey(password.Bytes(), stored.salt, stored.iterations, stored.memory, stored.lanes, hashLength)
	if err = ctx.Err(); err != nil {
		return recordError(span, err)
	}
	if subtle.ConstantTimeCompare(actual, stored.key) != 1 {
		return user.ErrInvalidCredentials
	}
	span.SetStatus(codes.Ok, "password verified")
	return nil
}

func (h *Argon2Hasher) acquireSlot(ctx context.Context) (func(), error) {
	select {
	case h.concurrentHashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	release := func() { <-h.concurrentHashSlots }
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

type argon2Hash struct {
	memory, iterations uint32
	lanes              uint8
	salt, key          []byte
}

func parseArgon2Hash(encoded string) (argon2Hash, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return argon2Hash{}, errInvalidHashFormat
	}
	hash, err := parseArgon2Parameters(parts[3])
	if err != nil {
		return argon2Hash{}, err
	}
	hash.salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(hash.salt) < 16 || len(hash.salt) > 64 {
		return argon2Hash{}, errInvalidHashSalt
	}
	hash.key, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash.key) != hashLength {
		return argon2Hash{}, errInvalidHashValue
	}
	return hash, nil
}

func parseArgon2Parameters(encoded string) (argon2Hash, error) {
	var hash argon2Hash
	n, err := fmt.Sscanf(encoded, "m=%d,t=%d,p=%d", &hash.memory, &hash.iterations, &hash.lanes)
	if err != nil || n != 3 || encoded != fmt.Sprintf("m=%d,t=%d,p=%d", hash.memory, hash.iterations, hash.lanes) ||
		!hash.withinLimits() {
		return argon2Hash{}, errInvalidHashParameters
	}
	return hash, nil
}

func (h argon2Hash) withinLimits() bool {
	return h.lanes >= 1 && h.lanes <= 4 && h.iterations >= 1 && h.iterations <= 5 && h.memory >= 8*uint32(h.lanes) &&
		h.memory <= 64*1024
}

func recordError(span trace.Span, err error) error {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return err
}
