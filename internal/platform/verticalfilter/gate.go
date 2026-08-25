// Package verticalfilter provides optional TTL caches so vertical Kafka consumers
// can skip irrelevant position.received work before heavy SQL / processed_events
// claims (TSO S7.2). Domain logic stays out of the ingest TX (plan D3).
package verticalfilter

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/waste"
)

const DefaultTTL = 60 * time.Second

// Gate caches tenant plan + vehicle relevance for vertical workers.
// When nil or Enabled=false, helpers treat everything as relevant (no-op).
type Gate struct {
	Pool    *pgxpool.Pool
	Enabled bool

	plans        *ttlcache.Cache[string]
	cold         *ttlcache.Cache[bool]
	schoolRun    *ttlcache.Cache[bool]
	wasteStops   *ttlcache.Cache[bool]
	rentalActive *ttlcache.Cache[bool]
}

// New builds an enabled gate. ttl <= 0 uses DefaultTTL.
func New(pool *pgxpool.Pool, ttl time.Duration) *Gate {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Gate{
		Pool:         pool,
		Enabled:      true,
		plans:        ttlcache.New[string](ttl),
		cold:         ttlcache.New[bool](ttl),
		schoolRun:    ttlcache.New[bool](ttl),
		wasteStops:   ttlcache.New[bool](ttl),
		rentalActive: ttlcache.New[bool](ttl),
	}
}

func (g *Gate) active() bool {
	return g != nil && g.Enabled && g.Pool != nil
}

// TenantEntitled reports whether the tenant plan includes entitlement.
// When inactive, returns true (caller falls through to existing checks).
func (g *Gate) TenantEntitled(ctx context.Context, tenantID, entitlement string) (bool, error) {
	if !g.active() || tenantID == "" || entitlement == "" {
		return true, nil
	}
	plan, err := g.tenantPlan(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return billing.HasEntitlement(plan, entitlement), nil
}

// ColdRelevant is true when the vehicle has enabled channels with active thresholds.
func (g *Gate) ColdRelevant(ctx context.Context, tenantID, vehicleID string) (bool, error) {
	if !g.active() || tenantID == "" || vehicleID == "" {
		return true, nil
	}
	key := vehicleKey(tenantID, vehicleID)
	if v, ok := g.cold.Get(key); ok {
		return v, nil
	}
	var has bool
	err := g.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM coldchain_channels c
			INNER JOIN coldchain_thresholds t
			  ON t.tenant_id = c.tenant_id AND t.channel_id = c.id AND t.active
			WHERE c.tenant_id=$1 AND c.vehicle_id=$2 AND c.enabled
		)`, tenantID, vehicleID).Scan(&has)
	if err != nil {
		return false, err
	}
	g.cold.Set(key, has)
	return has, nil
}

// SchoolRunRelevant is true when the vehicle has an in-progress school run today (UTC).
func (g *Gate) SchoolRunRelevant(ctx context.Context, tenantID, vehicleID string) (bool, error) {
	if !g.active() || tenantID == "" || vehicleID == "" {
		return true, nil
	}
	key := vehicleKey(tenantID, vehicleID)
	if v, ok := g.schoolRun.Get(key); ok {
		return v, nil
	}
	var has bool
	err := g.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM school_runs
			WHERE tenant_id=$1 AND vehicle_id=$2 AND status=$3
			  AND run_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
		)`, tenantID, vehicleID, school.RunInProgress).Scan(&has)
	if err != nil {
		return false, err
	}
	g.schoolRun.Set(key, has)
	return has, nil
}

// WasteStopsRelevant is true when the vehicle has pending stops on an in-progress waste run.
func (g *Gate) WasteStopsRelevant(ctx context.Context, tenantID, vehicleID string) (bool, error) {
	if !g.active() || tenantID == "" || vehicleID == "" {
		return true, nil
	}
	key := vehicleKey(tenantID, vehicleID)
	if v, ok := g.wasteStops.Get(key); ok {
		return v, nil
	}
	var has bool
	err := g.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM waste_run_stops rs
			INNER JOIN waste_runs r ON r.id = rs.run_id AND r.tenant_id = rs.tenant_id
			WHERE rs.tenant_id=$1 AND r.vehicle_id=$2 AND r.status=$3 AND rs.status=$4
		)`, tenantID, vehicleID, waste.RunInProgress, waste.StopPending).Scan(&has)
	if err != nil {
		return false, err
	}
	g.wasteStops.Set(key, has)
	return has, nil
}

// RentalActiveRelevant is true when the vehicle has an active checked-out rental agreement.
func (g *Gate) RentalActiveRelevant(ctx context.Context, tenantID, vehicleID string, asOf time.Time) (bool, error) {
	if !g.active() || tenantID == "" || vehicleID == "" {
		return true, nil
	}
	if asOf.IsZero() {
		asOf = time.Now().UTC()
	}
	key := vehicleKey(tenantID, vehicleID)
	if v, ok := g.rentalActive.Get(key); ok {
		return v, nil
	}
	var has bool
	err := g.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM rental_agreements a
			INNER JOIN rental_checkouts c ON c.agreement_id = a.id AND c.tenant_id = a.tenant_id
			WHERE a.tenant_id=$1 AND a.vehicle_id=$2 AND a.status=$3
			  AND c.checked_out_at <= $4
			  AND NOT EXISTS (
				SELECT 1 FROM rental_returns r
				WHERE r.agreement_id = a.id AND r.tenant_id = a.tenant_id AND r.returned_at <= $4
			  )
		)`, tenantID, vehicleID, rental.StatusActive, asOf.UTC()).Scan(&has)
	if err != nil {
		return false, err
	}
	g.rentalActive.Set(key, has)
	return has, nil
}

func (g *Gate) tenantPlan(ctx context.Context, tenantID string) (string, error) {
	if v, ok := g.plans.Get(tenantID); ok {
		return v, nil
	}
	var plan string
	err := g.Pool.QueryRow(ctx, `SELECT plan FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
	if err != nil {
		return "", err
	}
	g.plans.Set(tenantID, plan)
	return plan, nil
}

func vehicleKey(tenantID, vehicleID string) string {
	return fmt.Sprintf("%s:%s", tenantID, vehicleID)
}
