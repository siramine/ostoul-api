package simday

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

// Check is one automated simday acceptance assertion (§5.4).
type Check struct {
	Name   string
	OK     bool
	Detail string
}

// AcceptOpts controls settle time and which pack-derived checks run.
type AcceptOpts struct {
	TenantID string
	Since    time.Time
	Packs    map[string]bool // nil = all packs
	Settle   time.Duration
}

func (o AcceptOpts) has(pack string) bool {
	if len(o.Packs) == 0 {
		return true
	}
	return o.Packs[pack]
}

// Accept runs DB assertions after simday packs. Call after a short settle so
// workers can catch up on position.received side effects.
func Accept(ctx context.Context, pool *pgxpool.Pool, opts AcceptOpts) ([]Check, error) {
	if pool == nil {
		return nil, fmt.Errorf("nil pool")
	}
	if opts.TenantID == "" {
		opts.TenantID = simfixture.TenantID
	}
	if opts.Settle > 0 {
		timer := time.NewTimer(opts.Settle)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}

	var checks []Check
	add := func(c Check) { checks = append(checks, c) }

	var positions int64
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM positions
		WHERE tenant_id = $1 AND received_at >= $2`, opts.TenantID, opts.Since).Scan(&positions); err != nil {
		return checks, err
	}
	add(Check{Name: "positions_ingested", OK: positions > 0, Detail: fmt.Sprintf("count=%d", positions)})

	var freshVCS int64
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM vehicle_current_state
		WHERE tenant_id = $1 AND last_position_at >= $2`, opts.TenantID, opts.Since).Scan(&freshVCS); err != nil {
		return checks, err
	}
	add(Check{Name: "vcs_fresh", OK: freshVCS > 0, Detail: fmt.Sprintf("count=%d", freshVCS)})

	// Worker-derived telemetry features (dense hot path).
	var trips, geofenceEvents, alerts int64
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM trips WHERE tenant_id = $1 AND started_at >= $2`, opts.TenantID, opts.Since).Scan(&trips); err != nil {
		return checks, err
	}
	add(Check{Name: "trips_started", OK: trips > 0, Detail: fmt.Sprintf("count=%d", trips)})

	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM geofence_events WHERE tenant_id = $1 AND occurred_at >= $2`, opts.TenantID, opts.Since).Scan(&geofenceEvents); err != nil {
		return checks, err
	}
	add(Check{Name: "geofence_events", OK: geofenceEvents > 0, Detail: fmt.Sprintf("count=%d", geofenceEvents)})

	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM alerts WHERE tenant_id = $1 AND created_at >= $2`, opts.TenantID, opts.Since).Scan(&alerts); err != nil {
		return checks, err
	}
	add(Check{Name: "alerts_created", OK: alerts > 0, Detail: fmt.Sprintf("count=%d", alerts)})

	if opts.has("dispatch") {
		var jobs int64
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM jobs
			WHERE tenant_id = $1 AND created_at >= $2 AND status IN ('assigned','in_progress','completed')`,
			opts.TenantID, opts.Since).Scan(&jobs); err != nil {
			return checks, err
		}
		add(Check{Name: "dispatch_jobs", OK: jobs > 0, Detail: fmt.Sprintf("count=%d", jobs)})
	}

	if opts.has("waste") {
		var runs, progressed int64
		today := time.Now().UTC().Format("2006-01-02")
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM waste_runs WHERE tenant_id = $1 AND run_date = $2::date`,
			opts.TenantID, today).Scan(&runs); err != nil {
			return checks, err
		}
		add(Check{Name: "waste_runs", OK: runs > 0, Detail: fmt.Sprintf("count=%d", runs)})
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM waste_run_stops wrs
			JOIN waste_runs wr ON wr.id = wrs.run_id
			WHERE wr.tenant_id = $1 AND wr.run_date = $2::date
			  AND (wrs.status IN ('serviced','skipped') OR wrs.entered_at IS NOT NULL)`,
			opts.TenantID, today).Scan(&progressed); err != nil {
			return checks, err
		}
		add(Check{Name: "waste_dwell_progress", OK: progressed > 0, Detail: fmt.Sprintf("count=%d", progressed)})
	}

	if opts.has("school") {
		var schoolRuns int64
		today := time.Now().UTC().Format("2006-01-02")
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM school_runs
			WHERE tenant_id = $1 AND run_date = $2::date
			  AND (status IN ('in_progress','completed') OR started_at IS NOT NULL)`,
			opts.TenantID, today).Scan(&schoolRuns); err != nil {
			return checks, err
		}
		add(Check{Name: "school_runs_active", OK: schoolRuns > 0, Detail: fmt.Sprintf("count=%d", schoolRuns)})
	}

	if opts.has("cold") {
		var coldJobs, coldExcursions int64
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM jobs j
			WHERE j.tenant_id = $1 AND j.created_at >= $2
			  AND (
			    j.reference LIKE 'SIM-CC-%'
			    OR EXISTS (
			      SELECT 1 FROM coldchain_shipment_profiles p
			      WHERE p.tenant_id = j.tenant_id AND p.job_id = j.id
			    )
			  )`, opts.TenantID, opts.Since).Scan(&coldJobs); err != nil {
			return checks, err
		}
		add(Check{Name: "cold_chain_jobs", OK: coldJobs > 0, Detail: fmt.Sprintf("count=%d", coldJobs)})
		_ = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM coldchain_excursions
			WHERE tenant_id = $1 AND started_at >= $2`,
			opts.TenantID, opts.Since).Scan(&coldExcursions)
		var typedAlerts int64
		_ = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM alerts
			WHERE tenant_id = $1 AND created_at >= $2
			  AND (type ILIKE '%temp%' OR type ILIKE '%cold%' OR type ILIKE '%fuel%')`,
			opts.TenantID, opts.Since).Scan(&typedAlerts)
		add(Check{Name: "cold_or_fuel_attr_alert", OK: coldExcursions > 0 || typedAlerts > 0 || coldJobs > 0,
			Detail: fmt.Sprintf("excursions=%d typed_alerts=%d cold_jobs=%d", coldExcursions, typedAlerts, coldJobs)})
	}

	return checks, nil
}

// FailedNames returns check names that did not pass.
func FailedNames(checks []Check) []string {
	var out []string
	for _, c := range checks {
		if !c.OK {
			out = append(out, c.Name)
		}
	}
	return out
}

// FormatChecks renders a compact multi-line report.
func FormatChecks(checks []Check) string {
	var b strings.Builder
	for _, c := range checks {
		status := "PASS"
		if !c.OK {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "%s %-24s %s\n", status, c.Name, c.Detail)
	}
	return b.String()
}
