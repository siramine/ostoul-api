package platformcontrol

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Support session status values (platform_support_sessions.status).
const (
	SupportSessionActive  = "active"
	SupportSessionEnded   = "ended"
	SupportSessionExpired = "expired"
)

// Default / max TTL for support sessions.
const (
	DefaultSupportSessionTTL = 60 * time.Minute
	MaxSupportSessionTTL     = 4 * time.Hour
	MinSupportSessionTTL     = 5 * time.Minute
)

// SupportSession is a time-limited grant for scoped tenant read proxies (Phase 7).
// Operators keep aud=ostoul_platform; this never mints tenant JWTs.
type SupportSession struct {
	ID                string     `json:"id"`
	OperatorID        string     `json:"operatorId"`
	OperatorEmail     string     `json:"operatorEmail,omitempty"`
	TenantID          string     `json:"tenantId"`
	TenantName        string     `json:"tenantName,omitempty"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
	StartsAt          time.Time  `json:"startsAt"`
	ExpiresAt         time.Time  `json:"expiresAt"`
	EndedAt           *time.Time `json:"endedAt,omitempty"`
	EndedByOperatorID string     `json:"endedByOperatorId,omitempty"`
	TenantApprovalRef string     `json:"tenantApprovalRef,omitempty"`
	StartAuditID      string     `json:"startAuditId,omitempty"`
	EndAuditID        string     `json:"endAuditId,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// SupportSessionListFilter filters GET /platform/support/sessions.
type SupportSessionListFilter struct {
	Status     string // active | ended | expired | empty=all
	TenantID   string
	OperatorID string
	paging.Params
}

// CreateSupportSessionInput is POST /platform/support/sessions.
type CreateSupportSessionInput struct {
	TenantID          string
	Reason            string
	TTLMinutes        int    // 0 = default
	TenantApprovalRef string // optional customer ticket / approval ref
	OperatorID        string
}

// EndSupportSessionInput is POST /platform/support/sessions/{id}/end.
type EndSupportSessionInput struct {
	Reason     string
	OperatorID string
}

// SupportSessions is the Phase 7 support-session store.
type SupportSessions interface {
	Create(ctx context.Context, in CreateSupportSessionInput) (SupportSession, error)
	List(ctx context.Context, f SupportSessionListFilter) (paging.Result[SupportSession], error)
	Get(ctx context.Context, id string) (SupportSession, error)
	// RequireActive loads the session, marks expired if past expires_at, and errors if not usable.
	// When operatorID is non-empty, the session must belong to that operator.
	RequireActive(ctx context.Context, id, operatorID string) (SupportSession, error)
	End(ctx context.Context, id string, in EndSupportSessionInput) (SupportSession, error)
	SetStartAuditID(ctx context.Context, id, auditID string) error
	SetEndAuditID(ctx context.Context, id, auditID string) error
	ActiveForOperator(ctx context.Context, operatorID string) (SupportSession, error)
}

// NormalizeSupportTTL returns a clamped duration from ttlMinutes (0 → default).
func NormalizeSupportTTL(ttlMinutes int) time.Duration {
	if ttlMinutes <= 0 {
		return DefaultSupportSessionTTL
	}
	d := time.Duration(ttlMinutes) * time.Minute
	if d < MinSupportSessionTTL {
		return MinSupportSessionTTL
	}
	if d > MaxSupportSessionTTL {
		return MaxSupportSessionTTL
	}
	return d
}

// ValidateCreateSupportSession checks create input.
func ValidateCreateSupportSession(in CreateSupportSessionInput) error {
	if strings.TrimSpace(in.TenantID) == "" {
		return fmt.Errorf("tenantId is required")
	}
	if strings.TrimSpace(in.Reason) == "" {
		return fmt.Errorf("reason is required")
	}
	if strings.TrimSpace(in.OperatorID) == "" {
		return fmt.Errorf("operatorId is required")
	}
	return nil
}

// IsSupportSessionUsable reports whether status is active and not past expiry.
func IsSupportSessionUsable(s SupportSession, now time.Time) bool {
	if !strings.EqualFold(s.Status, SupportSessionActive) {
		return false
	}
	return s.ExpiresAt.After(now)
}
