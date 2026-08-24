package auth

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/platformcontrol"
)

// OperatorStore loads and updates platform_operators rows.
type OperatorStore interface {
	FindByEmail(ctx context.Context, email string) (platformcontrol.Operator, error)
	FindByID(ctx context.Context, id string) (platformcontrol.Operator, error)
	UpdateLastLogin(ctx context.Context, id string, at time.Time) error
	UpdatePasswordHash(ctx context.Context, id, passwordHash string, clearResetRequired bool) error
	SetPasswordResetRequired(ctx context.Context, id string, required bool) error
	SetMFAPending(ctx context.Context, id, secretEncrypted string) error
	ConfirmMFA(ctx context.Context, id string, enabledAt time.Time) error
	ResetMFA(ctx context.Context, id string) error
}

// TokenDenylist invalidates platform JWT ids before expiry.
type TokenDenylist interface {
	IsRevoked(ctx context.Context, jti string) (bool, error)
	Revoke(ctx context.Context, jti string, expiresAt time.Time) error
}

// RefreshStore persists hashed platform refresh tokens.
type RefreshStore interface {
	Create(ctx context.Context, operatorID string, ttl time.Duration, ip, userAgent string) (rawToken string, rec platformcontrol.RefreshRecord, err error)
	Consume(ctx context.Context, rawToken string) (platformcontrol.RefreshRecord, error)
	RevokeAllForOperator(ctx context.Context, operatorID string) error
}

// SecretBox encrypts MFA secrets at rest (OSTOUL_SECRETS_KEY).
type SecretBox interface {
	Encrypt(plaintext string) string
	Decrypt(ciphertext string) (string, error)
	HasKey() bool
}
