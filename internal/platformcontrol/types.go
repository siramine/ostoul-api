// Package platformcontrol is the Ostoul SaaS operator control plane (ADR-0016).
// Handlers pass explicit tenantId into tenant services — platform JWTs carry no tenant_id.
package platformcontrol

import (
	"context"
	"time"
)

// JWT audiences for the platform operator domain (distinct from tenant auth).
const (
	AudiencePlatform        = "ostoul_platform"
	AudiencePlatformRefresh = "ostoul_platform_refresh"
	AudiencePlatformMFA     = "ostoul_platform_mfa"

	DefaultAccessTTL  = 15 * time.Minute
	DefaultRefreshTTL = 8 * time.Hour
)

const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// Operator is a platform staff identity (platform_operators row).
type Operator struct {
	ID                    string     `json:"id"`
	Email                 string     `json:"email"`
	Name                  string     `json:"name"`
	Roles                 []string   `json:"roles"`
	Status                string     `json:"status"`
	MFAEnabled            bool       `json:"mfaEnabled"`
	PasswordResetRequired bool       `json:"passwordResetRequired"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	LastLoginAt           *time.Time `json:"lastLoginAt,omitempty"`
	PasswordHash          string     `json:"-"`
	MFASecret             string     `json:"-"`
}

// Principal is the authenticated platform operator for a request.
type Principal struct {
	OperatorID  string   `json:"operatorId"`
	Email       string   `json:"email"`
	Name        string   `json:"name"`
	Roles       []string `json:"roles"`
	MFAVerified bool     `json:"mfaVerified"`
}

type ctxKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// RefreshRecord is a persisted platform refresh token (hash stored; raw returned once).
type RefreshRecord struct {
	ID         string
	OperatorID string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	IP         string
	UserAgent  string
}

// AuditEntry is an append-only platform operator audit row.
type AuditEntry struct {
	ID             string         `json:"id"`
	OperatorID     string         `json:"operatorId"`
	OperatorEmail  string         `json:"operatorEmail"`
	Action         string         `json:"action"`
	TargetTenantID   string         `json:"targetTenantId,omitempty"`
	TargetTenantName string         `json:"targetTenantName,omitempty"`
	TargetResource   string         `json:"targetResource,omitempty"`
	Reason         string         `json:"reason,omitempty"`
	BeforeData     map[string]any `json:"beforeData,omitempty"`
	AfterData      map[string]any `json:"afterData,omitempty"`
	IP             string         `json:"ip,omitempty"`
	UserAgent      string         `json:"userAgent,omitempty"`
	RequestID      string         `json:"requestId,omitempty"`
	OccurredAt     time.Time      `json:"occurredAt"`
}

// TokenPair is a platform access + optional refresh token response.
type TokenPair struct {
	AccessToken      string `json:"accessToken"`
	TokenType        string `json:"tokenType"`
	ExpiresIn        int    `json:"expiresIn"`
	RefreshToken     string `json:"refreshToken,omitempty"`
	RefreshExpiresIn int    `json:"refreshExpiresIn,omitempty"`
}
