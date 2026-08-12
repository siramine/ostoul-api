// Package secrets provides at-rest encryption for sensitive TEXT columns (e.g. SSO client_secret).
//
// Set OSTOUL_SECRETS_KEY to a 32-byte raw key or standard base64 encoding of 32 bytes.
// Production deployments should always set OSTOUL_SECRETS_KEY. When the key is empty,
// Encrypt is a no-op (returns plaintext) so local/dev keeps working; Decrypt still
// accepts legacy plaintext and enc:v1: ciphertexts (the latter requires a key).
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const prefix = "enc:v1:"

// Box is an AES-256-GCM seal for short secrets.
type Box struct {
	gcm cipher.AEAD // nil when key unset (Encrypt no-op)
}

// New builds a Box from OSTOUL_SECRETS_KEY material.
// Accepted forms: empty (no-op encrypt), 32 raw bytes, or base64/std/raw-std of 32 bytes,
// or 64-char hex of 32 bytes.
func New(keyMaterial string) (*Box, error) {
	keyMaterial = strings.TrimSpace(keyMaterial)
	if keyMaterial == "" {
		return &Box{}, nil
	}
	key, err := parseKey(keyMaterial)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{gcm: gcm}, nil
}

func parseKey(s string) ([]byte, error) {
	if len(s) == 32 {
		return []byte(s), nil
	}
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, fmt.Errorf("OSTOUL_SECRETS_KEY must be 32 raw bytes, 64-char hex, or base64 of 32 bytes")
}

// HasKey reports whether Encrypt will produce enc:v1: ciphertexts.
func (b *Box) HasKey() bool {
	return b != nil && b.gcm != nil
}

// Encrypt seals plaintext. Empty key → returns plaintext unchanged.
// Values already prefixed with enc:v1: are returned as-is (idempotent).
func (b *Box) Encrypt(plaintext string) string {
	if plaintext == "" {
		return ""
	}
	if strings.HasPrefix(plaintext, prefix) {
		return plaintext
	}
	if b == nil || b.gcm == nil {
		return plaintext
	}
	nonce := make([]byte, b.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return plaintext
	}
	sealed := b.gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return prefix + base64.StdEncoding.EncodeToString(sealed)
}

// Decrypt opens enc:v1: ciphertext. Legacy plaintext (no prefix) is returned as-is.
func (b *Box) Decrypt(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	if !strings.HasPrefix(ciphertext, prefix) {
		return ciphertext, nil
	}
	if b == nil || b.gcm == nil {
		return "", errors.New("encrypted secret requires OSTOUL_SECRETS_KEY")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, prefix))
	if err != nil {
		return "", err
	}
	ns := b.gcm.NonceSize()
	if len(raw) < ns {
		return "", errors.New("ciphertext too short")
	}
	nonce, sealed := raw[:ns], raw[ns:]
	plain, err := b.gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
