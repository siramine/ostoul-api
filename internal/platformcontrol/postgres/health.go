package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platformcontrol"
)

// HealthRepo is the platform fleet-wide health read-model.
type HealthRepo struct{ Pool *pgxpool.Pool }

var _ platformcontrol.PlatformHealth = (*HealthRepo)(nil)

func (r *HealthRepo) FleetAggregates(ctx context.Context) (platformcontrol.FleetHealthAggregates, error) {
	var out platformcontrol.FleetHealthAggregates
	err := r.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::int FROM tenants) AS tenant_total,
			(SELECT count(*)::int FROM tenants t
			 LEFT JOIN subscriptions s ON s.tenant_id = t.id
			 WHERE lower(COALESCE(s.status, 'active')) = 'active') AS tenant_active,
			(SELECT count(*)::int FROM tenants t
			 LEFT JOIN subscriptions s ON s.tenant_id = t.id
			 WHERE lower(COALESCE(s.status, 'active')) = 'trialing') AS tenant_trialing,
			(SELECT count(*)::int FROM tenants t
			 LEFT JOIN subscriptions s ON s.tenant_id = t.id
			 WHERE lower(COALESCE(s.status, 'active')) = 'suspended') AS tenant_suspended,
			(SELECT count(*)::int FROM devices d WHERE d.deleted_at IS NULL) AS device_total,
			(SELECT count(*)::int FROM devices d WHERE d.deleted_at IS NULL AND d.state = 'online') AS device_online,
			(SELECT count(*)::int FROM devices d WHERE d.deleted_at IS NULL AND d.state = 'delayed') AS device_stale,
			(SELECT count(*)::int FROM devices d
			 WHERE d.deleted_at IS NULL AND d.state IS DISTINCT FROM 'online' AND d.state IS DISTINCT FROM 'delayed') AS device_offline
	`).Scan(
		&out.TenantTotal,
		&out.TenantActive,
		&out.TenantTrialing,
		&out.TenantSuspended,
		&out.DeviceTotal,
		&out.DeviceOnline,
		&out.DeviceStale,
		&out.DeviceOffline,
	)
	return out, err
}

func (r *HealthRepo) Ingestion(ctx context.Context) (platformcontrol.IngestionStats, error) {
	var out platformcontrol.IngestionStats
	err := r.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::bigint FROM event_outbox WHERE published_at IS NULL) AS outbox_pending,
			(SELECT count(*)::bigint FROM event_dlq WHERE COALESCE(status, 'pending') = 'pending') AS dlq_pending,
			COALESCE((
				SELECT EXTRACT(EPOCH FROM (now() - MIN(created_at)))::bigint
				FROM event_outbox WHERE published_at IS NULL
			), 0) AS oldest_outbox_age_sec
	`).Scan(&out.OutboxPending, &out.DLQPending, &out.OldestOutboxAgeSec)
	return out, err
}

func (r *HealthRepo) IngestionHistory(ctx context.Context, hours int) (platformcontrol.IngestionHistory, error) {
	if hours < 1 {
		hours = 1
	}
	if hours > 168 {
		hours = 168
	}
	now := time.Now().UTC()
	rows, err := r.Pool.Query(ctx, `
		WITH bounds AS (
			SELECT
				date_trunc('hour', now() AT TIME ZONE 'UTC' - ($1::int - 1) * interval '1 hour') AS range_start,
				date_trunc('hour', now() AT TIME ZONE 'UTC') AS range_end
		),
		buckets AS (
			SELECT
				gs AS bucket_start,
				gs + interval '1 hour' AS bucket_end,
				LEAST(gs + interval '1 hour', now() AT TIME ZONE 'UTC') AS as_of
			FROM bounds b,
			generate_series(b.range_start, b.range_end, interval '1 hour') AS gs
		)
		SELECT
			b.bucket_start,
			b.bucket_end,
			(
				SELECT count(*)::bigint
				FROM event_outbox o
				WHERE o.created_at <= b.as_of
				  AND (o.published_at IS NULL OR o.published_at > b.as_of)
			) AS outbox_pending,
			(
				SELECT count(*)::bigint
				FROM event_dlq d
				WHERE d.created_at <= b.as_of
				  AND (d.resolved_at IS NULL OR d.resolved_at > b.as_of)
			) AS dlq_pending,
			(
				SELECT count(*)::bigint
				FROM event_outbox o
				WHERE o.published_at >= b.bucket_start
				  AND o.published_at < b.bucket_end
			) AS outbox_processed
		FROM buckets b
		ORDER BY b.bucket_start ASC
	`, hours)
	if err != nil {
		return platformcontrol.IngestionHistory{}, err
	}
	defer rows.Close()

	out := platformcontrol.IngestionHistory{
		AsOf:      now,
		Hours:     hours,
		BucketSec: 3600,
		Source:    "event_outbox_event_dlq",
		Buckets:   make([]platformcontrol.IngestionHistoryBucket, 0, hours),
	}
	for rows.Next() {
		var b platformcontrol.IngestionHistoryBucket
		if err := rows.Scan(
			&b.Start,
			&b.End,
			&b.OutboxPending,
			&b.DLQPending,
			&b.OutboxProcessed,
		); err != nil {
			return platformcontrol.IngestionHistory{}, err
		}
		out.Buckets = append(out.Buckets, b)
	}
	return out, rows.Err()
}

func (r *HealthRepo) ListHealthCandidates(ctx context.Context) ([]platformcontrol.TenantHealthCandidate, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT
			t.id,
			t.name,
			COALESCE(NULLIF(lower(t.plan), ''), 'starter') AS plan,
			COALESCE(sub.status, 'active') AS status,
			sub.trial_ends_at,
			COALESCE(rel.online, 0)::int,
			COALESCE(rel.stale, 0)::int,
			COALESCE(rel.offline, 0)::int,
			COALESCE(dc.devices, 0)::int,
			COALESCE(vc.vehicles, 0)::int,
			COALESCE(uc.users, 0)::int,
			dc.last_message_at,
			COALESCE(dlq.pending, 0)::int
		FROM tenants t
		LEFT JOIN subscriptions sub ON sub.tenant_id = t.id
		LEFT JOIN LATERAL (
			SELECT COUNT(*)::int AS vehicles
			FROM vehicles v WHERE v.tenant_id = t.id
		) vc ON true
		LEFT JOIN LATERAL (
			SELECT
				COUNT(*)::int AS devices,
				MAX(d.last_message_at) AS last_message_at
			FROM devices d
			WHERE d.tenant_id = t.id AND d.deleted_at IS NULL
		) dc ON true
		LEFT JOIN LATERAL (
			SELECT COUNT(*)::int AS users
			FROM org_users ou
			WHERE ou.tenant_id = t.id AND lower(ou.status) NOT IN ('erased', 'disabled')
		) uc ON true
		LEFT JOIN LATERAL (
			SELECT count(*)::int AS pending
			FROM event_dlq e
			WHERE e.tenant_id = t.id AND COALESCE(e.status, 'pending') = 'pending'
		) dlq ON true
		LEFT JOIN LATERAL (
			WITH states AS (
				SELECT
					CASE
						WHEN cs.vehicle_id IS NULL THEN 'offline'
						WHEN cs.presence = 'offline' THEN 'offline'
						WHEN cs.presence = 'stale' THEN 'stale'
						WHEN cs.presence = 'online'
						 AND cs.updated_at + cs.stale_after < now() THEN 'stale'
						WHEN cs.presence = 'online' THEN 'online'
						ELSE 'offline'
					END AS eff_presence
				FROM vehicles v
				LEFT JOIN vehicle_current_state cs
				  ON cs.vehicle_id = v.id AND cs.tenant_id = v.tenant_id
				WHERE v.tenant_id = t.id
			)
			SELECT
				count(*) FILTER (WHERE eff_presence = 'online')::int AS online,
				count(*) FILTER (WHERE eff_presence = 'stale')::int AS stale,
				count(*) FILTER (WHERE eff_presence = 'offline')::int AS offline
			FROM states
		) rel ON true
		ORDER BY t.name ASC, t.id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []platformcontrol.TenantHealthCandidate
	for rows.Next() {
		var c platformcontrol.TenantHealthCandidate
		var trialEnds *time.Time
		if err := rows.Scan(
			&c.ID,
			&c.Name,
			&c.Plan,
			&c.SubscriptionStatus,
			&trialEnds,
			&c.Online,
			&c.Stale,
			&c.Offline,
			&c.DeviceCount,
			&c.VehicleCount,
			&c.UserCount,
			&c.LastMessageAt,
			&c.PendingDLQ,
		); err != nil {
			return nil, err
		}
		c.Plan = billing.NormalizePlan(c.Plan)
		c.TrialEndsAt = trialEnds
		limits := billing.LimitsForPlan(c.Plan)
		c.QuotaVehicles = platformcontrol.QuotaRatio(c.VehicleCount, limits.MaxVehicles)
		c.QuotaDevices = platformcontrol.QuotaRatio(c.DeviceCount, limits.MaxDevices)
		c.QuotaSeats = platformcontrol.QuotaRatio(c.UserCount, limits.MaxSeats)
		out = append(out, c)
	}
	return out, rows.Err()
}
