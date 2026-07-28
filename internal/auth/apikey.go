package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// APIKeyRecord is a persisted machine credential (secret shown only once).
type APIKeyRecord struct {
	ID         string
	TenantID   string
	Name       string
	Prefix     string
	Scopes     string
	Status     string
	SecretHash string
}

// APIKeyLookup resolves active keys by prefix for authentication.
type APIKeyLookup interface {
	FindActiveByPrefix(ctx context.Context, prefix string) (APIKeyRecord, error)
	TouchLastUsed(ctx context.Context, id string, at string) error
}

// HashAPIKey returns a hex SHA-256 digest of the raw secret.
func HashAPIKey(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// APIKeyPrefix returns the lookup prefix stored alongside the hash.
func APIKeyPrefix(secret string) string {
	if len(secret) > 12 {
		return secret[:12]
	}
	return secret
}

// APIKeyAuthenticator validates ost_… secrets (Bearer or X-Api-Key).
type APIKeyAuthenticator struct {
	Keys APIKeyLookup
}

func (a *APIKeyAuthenticator) Authenticate(ctx context.Context, token string) (Principal, error) {
	token = strings.TrimSpace(token)
	if a == nil || a.Keys == nil || token == "" || !strings.HasPrefix(token, "ost_") {
		return Principal{}, apperr.Unauthorized("invalid api key")
	}
	prefix := APIKeyPrefix(token)
	rec, err := a.Keys.FindActiveByPrefix(ctx, prefix)
	if err != nil || rec.SecretHash == "" {
		return Principal{}, apperr.Unauthorized("invalid api key")
	}
	if HashAPIKey(token) != rec.SecretHash {
		return Principal{}, apperr.Unauthorized("invalid api key")
	}
	_ = a.Keys.TouchLastUsed(ctx, rec.ID, time.Now().UTC().Format(time.RFC3339))
	roles := scopesToRoles(rec.Scopes)
	return Principal{
		UserID:   "apikey:" + rec.ID,
		TenantID: rec.TenantID,
		Email:    "",
		Name:     rec.Name,
		Roles:    roles,
	}, nil
}

func scopesToRoles(scopes string) []string {
	parts := strings.Split(scopes, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, "apikey:"+p)
		}
	}
	if len(out) == 0 {
		out = []string{"apikey:read"}
	}
	return out
}
