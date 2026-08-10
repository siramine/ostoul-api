package retention

import (
	"context"
	"time"
)

// Settings is per-tenant telemetry retention / legal hold.
type Settings struct {
	TenantID      string    `json:"tenantId"`
	RetentionDays int       `json:"retentionDays"`
	LegalHold     bool      `json:"legalHold"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// PatchInput updates retention settings.
type PatchInput struct {
	RetentionDays *int  `json:"retentionDays"`
	LegalHold     *bool `json:"legalHold"`
}

// Service is the retention settings boundary.
type Service interface {
	Get(ctx context.Context, tenantID string) (Settings, error)
	Patch(ctx context.Context, tenantID string, in PatchInput) (Settings, error)
}
