// Package governance is COMP-12 enterprise governance (tenant break-glass + trust summary).
package governance

import (
	"context"
	"time"
)

const (
	StatusActive  = "active"
	StatusRevoked = "revoked"
	StatusExpired = "expired"

	DefaultTTLMinutes = 60
	MaxTTLMinutes     = 8 * 60
)

// Grant is a time-boxed Admin-equivalent elevation within one tenant.
type Grant struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenantId"`
	TargetUserID     string     `json:"targetUserId"`
	TargetEmail      string     `json:"targetEmail,omitempty"`
	GrantedByUserID  string     `json:"grantedByUserId"`
	Reason           string     `json:"reason"`
	Status           string     `json:"status"`
	StartsAt         time.Time  `json:"startsAt"`
	ExpiresAt        time.Time  `json:"expiresAt"`
	RevokedAt        *time.Time `json:"revokedAt,omitempty"`
	RevokedByUserID  string     `json:"revokedByUserId,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type CreateGrantInput struct {
	TargetUserID string `json:"targetUserId"`
	Reason       string `json:"reason"`
	TTLMinutes   int    `json:"ttlMinutes"`
}

type ListFilter struct {
	Status string // active | all (default all recent)
	Limit  int
}

// TrustSummary is a lightweight Admin trust panel (not platform SLO / Kafka health).
type TrustSummary struct {
	AsOf    time.Time         `json:"asOf"`
	Honesty string            `json:"honesty"`
	BreakGlass TrustBreakGlass `json:"breakGlass"`
	Exports    TrustExports    `json:"exports"`
	Immobilize TrustImmobilize `json:"immobilize"`
	Audit      TrustAudit      `json:"audit"`
}

type TrustBreakGlass struct {
	Active           int `json:"active"`
	CreatedLast24h   int `json:"createdLast24h"`
}

type TrustExports struct {
	CreatedLast24h int `json:"createdLast24h"`
}

type TrustImmobilize struct {
	RequestedLast24h int `json:"requestedLast24h"`
	ApprovedLast24h  int `json:"approvedLast24h"`
}

type TrustAudit struct {
	MutationsLast24h int `json:"mutationsLast24h"`
}

// Service manages tenant break-glass grants and trust read models.
type Service interface {
	CreateGrant(ctx context.Context, tenantID, actorUserID string, in CreateGrantInput) (Grant, error)
	GetGrant(ctx context.Context, tenantID, id string) (Grant, error)
	ListGrants(ctx context.Context, tenantID string, f ListFilter) ([]Grant, error)
	RevokeGrant(ctx context.Context, tenantID, id, actorUserID string) (Grant, error)
	// ActiveGrantForUser returns the live elevation for a member, if any (lazy-expires).
	ActiveGrantForUser(ctx context.Context, tenantID, userID string) (Grant, bool, error)
	TrustSummary(ctx context.Context, tenantID string) (TrustSummary, error)
}
