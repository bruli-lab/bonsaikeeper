package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const tokenBytes = 32

var (
	ErrInvalidToken = errors.New("invalid session token")
	ErrNotFound     = errors.New("session not found")
	ErrInvalidTTL   = errors.New("session lifetime must be positive")
)

type Token struct {
	value string
}

func GenerateToken() (Token, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return Token{}, fmt.Errorf("failed to generate session token: %w", err)
	}
	return Token{value: base64.RawURLEncoding.EncodeToString(raw)}, nil
}

func ParseToken(value string) (Token, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) != tokenBytes {
		return Token{}, ErrInvalidToken
	}
	return Token{value: value}, nil
}

func (t Token) Value() string {
	return t.value
}

func (t Token) Hash() string {
	sum := sha256.Sum256([]byte(t.value))
	return hex.EncodeToString(sum[:])
}

func (Token) String() string {
	return "[REDACTED]"
}

func (Token) GoString() string {
	return "[REDACTED]"
}

type Session struct {
	tokenHash string
	userID    uuid.UUID
	createdAt time.Time
	expiresAt time.Time
}

func New(token Token, userID uuid.UUID, now time.Time, ttl time.Duration) (*Session, error) {
	if ttl <= 0 {
		return nil, ErrInvalidTTL
	}
	if token.value == "" {
		return nil, ErrInvalidToken
	}
	return &Session{tokenHash: token.Hash(), userID: userID, createdAt: now, expiresAt: now.Add(ttl)}, nil
}

func Restore(tokenHash string, userID uuid.UUID, createdAt, expiresAt time.Time) *Session {
	return &Session{tokenHash: tokenHash, userID: userID, createdAt: createdAt, expiresAt: expiresAt}
}

func (s *Session) TokenHash() string {
	return s.tokenHash
}

func (s *Session) UserID() uuid.UUID {
	return s.userID
}

func (s *Session) CreatedAt() time.Time {
	return s.createdAt
}

func (s *Session) ExpiresAt() time.Time {
	return s.expiresAt
}

func (s *Session) IsExpired(now time.Time) bool {
	return !now.Before(s.expiresAt)
}
