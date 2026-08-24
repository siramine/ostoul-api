package platformcontrol

import (
	"context"
	"time"
)

// PlatformHealthSummary is GET /platform/health/summary.
type PlatformHealthSummary struct {
	AsOf       time.Time                 `json:"asOf"`
	Tenants    PlatformTenantHealthCounts `json:"tenants"`
	Devices    PlatformDeviceHealthCounts `json:"devices"`
	Ingestion  IngestionStats             `json:"ingestion"`
	Services   PlatformServiceStatus      `json:"services"`
}

// PlatformTenantHealthCounts mixes subscription tallies with evaluated health.
type PlatformTenantHealthCounts struct {
	Total     int `json:"total"`
	Active    int `json:"active"`
	Trialing  int `json:"trialing"`
	Suspended int `json:"suspended"`
	Degraded  int `json:"degraded"`
	Critical  int `json:"critical"`
}

// PlatformDeviceHealthCounts is fleet-wide device presence.
type PlatformDeviceHealthCounts struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Stale   int `json:"stale"`
	Offline int `json:"offline"`
}

// IngestionStats is outbox + DLQ backlog (also GET /platform/health/ingestion).
type IngestionStats struct {
	OutboxPending      int64 `json:"outboxPending"`
	DLQPending         int64 `json:"dlqPending"`
	OldestOutboxAgeSec int64 `json:"oldestOutboxAgeSec"`
}

// PlatformServiceStatus mirrors soft /ready probes for the control dashboard.
type PlatformServiceStatus struct {
	API      string                 `json:"api"`
	Database string                 `json:"database"`
	Routing  PlatformRoutingStatus  `json:"routing"`
}

// PlatformRoutingStatus is soft OSRM reachability (never fails the health HTTP call).
type PlatformRoutingStatus struct {
	Configured bool `json:"configured"`
	Healthy    bool `json:"healthy,omitempty"`
}

// DegradedTenant is one row from GET /platform/health/tenants/degraded.
type DegradedTenant struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	Plan                 string         `json:"plan"`
	SubscriptionStatus   string         `json:"subscriptionStatus"`
	Status               string         `json:"status"` // health: degraded | critical
	AsOf                 time.Time      `json:"asOf"`
	Signals              []HealthSignal `json:"signals"`
	RecommendedActions   []string       `json:"recommendedActions,omitempty"`
	Counts               TenantCounts   `json:"counts"`
}

// TenantHealthCandidate carries inputs to EvaluateTenantHealth plus directory fields.
type TenantHealthCandidate struct {
	ID                 string
	Name               string
	Plan               string
	SubscriptionStatus string
	TrialEndsAt        *time.Time
	Online             int
	Stale              int
	Offline            int
	DeviceCount        int
	VehicleCount       int
	UserCount          int
	LastMessageAt      *time.Time
	PendingDLQ         int
	QuotaVehicles      float64
	QuotaDevices       float64
	QuotaSeats         float64
}

// HealthInputs converts a candidate into evaluation inputs.
func (c TenantHealthCandidate) HealthInputs(now time.Time) HealthInputs {
	return HealthInputs{
		SubscriptionStatus: c.SubscriptionStatus,
		TrialEndsAt:        c.TrialEndsAt,
		Online:             c.Online,
		Stale:              c.Stale,
		Offline:            c.Offline,
		DeviceCount:        c.DeviceCount,
		LastMessageAt:      c.LastMessageAt,
		PendingDLQ:         c.PendingDLQ,
		QuotaVehicles:      c.QuotaVehicles,
		QuotaDevices:       c.QuotaDevices,
		QuotaSeats:         c.QuotaSeats,
		Now:                now,
	}
}

// FleetHealthAggregates are raw SQL tallies before health evaluation.
type FleetHealthAggregates struct {
	TenantTotal     int
	TenantActive    int
	TenantTrialing  int
	TenantSuspended int
	DeviceTotal     int
	DeviceOnline    int
	DeviceStale     int
	DeviceOffline   int
}

// IngestionHistoryBucket is one hourly bucket in GET /platform/health/ingestion/history.
type IngestionHistoryBucket struct {
	Start            time.Time `json:"start"`
	End              time.Time `json:"end"`
	OutboxPending    int64     `json:"outboxPending"`
	DLQPending       int64     `json:"dlqPending"`
	OutboxProcessed  int64     `json:"outboxProcessed"`
}

// IngestionHistory is a derived time series from event_outbox + event_dlq (no snapshot table).
type IngestionHistory struct {
	AsOf      time.Time                `json:"asOf"`
	Hours     int                      `json:"hours"`
	BucketSec int                      `json:"bucketSec"`
	Source    string                   `json:"source"`
	Buckets   []IngestionHistoryBucket `json:"buckets"`
}

// PlatformHealth is the cross-tenant health read-model (Phase 5).
type PlatformHealth interface {
	FleetAggregates(ctx context.Context) (FleetHealthAggregates, error)
	Ingestion(ctx context.Context) (IngestionStats, error)
	IngestionHistory(ctx context.Context, hours int) (IngestionHistory, error)
	ListHealthCandidates(ctx context.Context) ([]TenantHealthCandidate, error)
}

// BuildDegradedTenants evaluates candidates and returns degraded/critical rows.
func BuildDegradedTenants(cands []TenantHealthCandidate, now time.Time) []DegradedTenant {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	out := make([]DegradedTenant, 0)
	for _, c := range cands {
		h := EvaluateTenantHealth(c.HealthInputs(now))
		if h.Status != HealthDegraded && h.Status != HealthCritical {
			continue
		}
		out = append(out, DegradedTenant{
			ID:                 c.ID,
			Name:               c.Name,
			Plan:               c.Plan,
			SubscriptionStatus: c.SubscriptionStatus,
			Status:             h.Status,
			AsOf:               h.AsOf,
			Signals:            h.Signals,
			RecommendedActions: h.RecommendedActions,
			Counts: TenantCounts{
				Vehicles:       c.VehicleCount,
				Devices:        c.DeviceCount,
				Users:          c.UserCount,
				OnlineDevices:  c.Online,
				OfflineDevices: c.Stale + c.Offline,
			},
		})
	}
	return out
}

// CountHealthStatuses returns degraded + critical counts from candidates.
func CountHealthStatuses(cands []TenantHealthCandidate, now time.Time) (degraded, critical int) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, c := range cands {
		switch EvaluateTenantHealth(c.HealthInputs(now)).Status {
		case HealthDegraded:
			degraded++
		case HealthCritical:
			critical++
		}
	}
	return degraded, critical
}
