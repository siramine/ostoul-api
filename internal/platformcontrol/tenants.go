package platformcontrol

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/pkg/paging"
)

// TenantCounts are directory/detail fleet size metrics for a tenant.
type TenantCounts struct {
	Vehicles       int `json:"vehicles"`
	Devices        int `json:"devices"`
	Users          int `json:"users"`
	OnlineDevices  int `json:"onlineDevices"`
	OfflineDevices int `json:"offlineDevices"`
}

// QuotaUtilization is usage/limit for plan caps (0 when unlimited).
type QuotaUtilization struct {
	Vehicles float64 `json:"vehicles"`
	Devices  float64 `json:"devices"`
	Seats    float64 `json:"seats"`
}

// TenantSummary is the platform directory / detail read-model DTO.
type TenantSummary struct {
	ID               string           `json:"id"`
	Name             string           `json:"name"`
	Plan             string           `json:"plan"`
	Status           string           `json:"status"`
	CreatedAt        time.Time        `json:"createdAt"`
	CountryCode      string           `json:"countryCode,omitempty"`
	Timezone         string           `json:"timezone,omitempty"`
	DefaultLocale    string           `json:"defaultLocale,omitempty"`
	Currency         string           `json:"currency,omitempty"`
	InternalNotes    string           `json:"internalNotes,omitempty"`
	Counts           TenantCounts     `json:"counts"`
	LastActivityAt   *time.Time       `json:"lastActivityAt,omitempty"`
	QuotaUtilization QuotaUtilization `json:"quotaUtilization"`
}

// ListTenantsFilter narrows the platform tenant directory.
type ListTenantsFilter struct {
	Query        string // q — name or id substring
	Status       string // subscriptions.status
	Plan         string
	BillingAlert string // past_due | suspended | trial_ending
	Sort         string // createdAt | name | lastActivity (prefix - for desc)
	paging.Params
}

// AuditListFilter filters tenant audit_entries for platform inspection.
type AuditListFilter struct {
	Action string
	Actor  string
	Entity string
	From   *time.Time
	To     *time.Time
	paging.Params
}

// TenantAuditEntry mirrors catalog audit fields for platform list responses.
type TenantAuditEntry struct {
	ID       string `json:"id"`
	TenantID string `json:"tenantId"`
	Actor    string `json:"actor"`
	Action   string `json:"action"`
	Entity   string `json:"entity"`
	Time     string `json:"time"`
	IP       string `json:"ip"`
}

// Health levels and overall statuses (transparent — not an opaque score).
const (
	HealthHealthy  = "healthy"
	HealthDegraded = "degraded"
	HealthCritical = "critical"
	HealthUnknown  = "unknown"

	SignalOK       = "ok"
	SignalDegraded = "degraded"
	SignalCritical = "critical"
	SignalUnknown  = "unknown"
)

// HealthSignal is one named health input with level + human detail.
type HealthSignal struct {
	Code   string `json:"code"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
}

// TenantHealth is GET /platform/tenants/{id}/health.
type TenantHealth struct {
	Status              string         `json:"status"`
	AsOf                time.Time      `json:"asOf"`
	Signals             []HealthSignal `json:"signals"`
	RecommendedActions  []string       `json:"recommendedActions,omitempty"`
}

// TenantDirectory is the platform cross-tenant read-model (explicit tenantId scoping).
type TenantDirectory interface {
	List(ctx context.Context, f ListTenantsFilter) (paging.Result[TenantSummary], error)
	Get(ctx context.Context, tenantID string) (TenantSummary, error)
	Patch(ctx context.Context, tenantID string, in TenantPatch) (TenantSummary, error)
	ListAudit(ctx context.Context, tenantID string, f AuditListFilter) (paging.Result[TenantAuditEntry], error)
	PendingDLQCount(ctx context.Context, tenantID string) (int, error)
	LastDeviceMessageAt(ctx context.Context, tenantID string) (*time.Time, error)
}

// TenantPatch is PATCH /platform/tenants/{id} metadata (nil fields = unchanged).
type TenantPatch struct {
	Name          *string
	CountryCode   *string
	Timezone      *string
	DefaultLocale *string
	Currency      *string
	InternalNotes *string
}

// QuotaRatio returns used/limit, or 0 when unlimited (limit <= 0).
func QuotaRatio(used, limit int) float64 {
	if limit <= 0 {
		return 0
	}
	return float64(used) / float64(limit)
}
