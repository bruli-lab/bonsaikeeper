package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/google/uuid"
)

type Box struct {
	aead cipher.AEAD
}

func New(key []byte) (*Box, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the secret key: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare the secret key: %w", err)
	}
	return &Box{aead: aead}, nil
}

func (b *Box) Seal(ownerID uuid.UUID, secret backup.Secret) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("failed to seal the secret: %w", err)
	}
	return b.aead.Seal(nonce, nonce, []byte(secret.Value()), ownerID[:]), nil
}

func (b *Box) Open(ownerID uuid.UUID, sealed []byte) (backup.Secret, error) {
	size := b.aead.NonceSize()
	if len(sealed) < size {
		return backup.Secret{}, backup.ErrSecretUnusable
	}
	plain, err := b.aead.Open(nil, sealed[:size], sealed[size:], ownerID[:])
	if err != nil {
		return backup.Secret{}, backup.ErrSecretUnusable
	}
	return backup.ParseSecret(string(plain))
}
