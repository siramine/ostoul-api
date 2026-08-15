package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// AlertCreator creates alert rows for misses / incomplete routes.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

func (s *Service) TenantHasWaste(ctx context.Context, tenantID string) (bool, error) {
	var plan string
	err := s.Pool.QueryRow(ctx, `SELECT plan FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return billing.HasEntitlement(plan, billing.EntitlementWaste), nil
}

func (s *Service) ServiceStop(ctx context.Context, tenantID, runID, stopID string, in waste.ServiceStopInput) (waste.RunStop, error) {
	method := waste.NormalizeVerifyMethod(in.Method)
	if method == "" {
		return waste.RunStop{}, apperr.Validation("invalid method", apperr.FieldIssue{Field: "method", Issue: "invalid"})
	}
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return waste.RunStop{}, err
	}
	if run.Status != waste.RunInProgress {
		return waste.RunStop{}, apperr.Conflict(fmt.Sprintf("cannot service stop when run is %s", run.Status))
	}
	st, err := s.loadRunStop(ctx, tenantID, runID, stopID)
	if err != nil {
		return waste.RunStop{}, err
	}
	if st.Status == waste.StopServiced {
		return st, nil
	}
	if st.Status != waste.StopPending {
		return waste.RunStop{}, apperr.Conflict(fmt.Sprintf("cannot service stop in status %s", st.Status))
	}
	now := time.Now().UTC()
	if method == waste.VerifyDwell {
		if st.EnteredAt == nil {
			return waste.RunStop{}, apperr.Conflict("dwell verify requires geofence/radius entry")
		}
		if now.Sub(st.EnteredAt.UTC()) < time.Duration(waste.DefaultDwellSec)*time.Second {
			return waste.RunStop{}, apperr.Conflict(fmt.Sprintf("dwell requires ≥%ds in stop area", waste.DefaultDwellSec))
		}
	}

	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_run_stops SET status=$4, serviced_at=$5, skipped_at=NULL, verify_method=$6
		WHERE tenant_id=$1 AND run_id=$2 AND stop_id=$3 AND status=$7`,
		tenantID, runID, stopID, waste.StopServiced, now, method, waste.StopPending,
	)
	if err != nil {
		return waste.RunStop{}, err
	}
	if err := s.insertStopEvent(ctx, tenantID, runID, stopID, waste.EventServiced, method, run.VehicleID, in.Lat, in.Lng, strings.TrimSpace(in.Notes), strings.TrimSpace(in.EvidenceObjectKey)); err != nil {
		return waste.RunStop{}, err
	}
	s.publish(ctx, eventbus.TypeWasteStopServiced, tenantID, "waste.stop_serviced:"+runID+":"+stopID, map[string]any{
		"runId": runID, "stopId": stopID, "routeId": run.RouteID,
		"vehicleId": run.VehicleID, "verifyMethod": method,
		"hasEvidence": strings.TrimSpace(in.EvidenceObjectKey) != "",
	})
	return s.loadRunStop(ctx, tenantID, runID, stopID)
}

func (s *Service) SkipStop(ctx context.Context, tenantID, runID, stopID string, in waste.SkipStopInput) (waste.RunStop, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return waste.RunStop{}, err
	}
	if run.Status != waste.RunInProgress {
		return waste.RunStop{}, apperr.Conflict(fmt.Sprintf("cannot skip stop when run is %s", run.Status))
	}
	st, err := s.loadRunStop(ctx, tenantID, runID, stopID)
	if err != nil {
		return waste.RunStop{}, err
	}
	if st.Status == waste.StopSkipped {
		return st, nil
	}
	if st.Status != waste.StopPending {
		return waste.RunStop{}, apperr.Conflict(fmt.Sprintf("cannot skip stop in status %s", st.Status))
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_run_stops SET status=$4, skipped_at=$5, serviced_at=NULL, verify_method='', entered_at=NULL
		WHERE tenant_id=$1 AND run_id=$2 AND stop_id=$3 AND status=$6`,
		tenantID, runID, stopID, waste.StopSkipped, now, waste.StopPending,
	)
	if err != nil {
		return waste.RunStop{}, err
	}
	if err := s.insertStopEvent(ctx, tenantID, runID, stopID, waste.EventSkipped, "", run.VehicleID, nil, nil, strings.TrimSpace(in.Notes), ""); err != nil {
		return waste.RunStop{}, err
	}
	return s.loadRunStop(ctx, tenantID, runID, stopID)
}

func (s *Service) ListMisses(ctx context.Context, tenantID string, f waste.MissListFilter) ([]waste.Miss, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `
		SELECT m.id, m.tenant_id, m.run_id, m.stop_id, m.route_id, COALESCE(rt.name, ''),
		       m.contract_id, to_char(m.run_date, 'YYYY-MM-DD'), m.stop_name, m.seq, m.reason,
		       m.vehicle_id, m.alert_id, m.created_at
		FROM waste_misses m
		LEFT JOIN waste_routes rt ON rt.id = m.route_id AND rt.tenant_id = m.tenant_id
		WHERE m.tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if d := strings.TrimSpace(f.Date); d != "" {
		day, _, err := parseRunDate(d)
		if err != nil {
			return nil, err
		}
		q += fmt.Sprintf(` AND m.run_date=$%d::date`, n)
		args = append(args, day)
		n++
	}
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND m.route_id=$%d`, n)
		args = append(args, rid)
		n++
	}
	if runID := strings.TrimSpace(f.RunID); runID != "" {
		q += fmt.Sprintf(` AND m.run_id=$%d`, n)
		args = append(args, runID)
		n++
	}
	if cid := strings.TrimSpace(f.Contract); cid != "" {
		q += fmt.Sprintf(` AND m.contract_id=$%d`, n)
		args = append(args, cid)
		n++
	}
	q += fmt.Sprintf(` ORDER BY m.run_date DESC, m.created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]waste.Miss, 0)
	for rows.Next() {
		var m waste.Miss
		if err := rows.Scan(
			&m.ID, &m.TenantID, &m.RunID, &m.StopID, &m.RouteID, &m.RouteName,
			&m.ContractID, &m.RunDate, &m.StopName, &m.Seq, &m.Reason,
			&m.VehicleID, &m.AlertID, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) ListActiveRunStopsByVehicle(ctx context.Context, tenantID, vehicleID string) ([]waste.RunStop, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT rs.run_id, rs.stop_id, rs.tenant_id, rs.seq, rs.name, rs.geofence_id, rs.lat, rs.lng, rs.radius_m,
		       rs.status, rs.serviced_at, rs.skipped_at, rs.verify_method, rs.entered_at, ''::text
		FROM waste_run_stops rs
		INNER JOIN waste_runs r ON r.id = rs.run_id AND r.tenant_id = rs.tenant_id
		WHERE rs.tenant_id=$1 AND r.vehicle_id=$2 AND r.status=$3 AND rs.status=$4
		ORDER BY rs.seq ASC`,
		tenantID, vehicleID, waste.RunInProgress, waste.StopPending,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]waste.RunStop, 0)
	for rows.Next() {
		st, err := scanRunStop(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) MarkStopEntered(ctx context.Context, tenantID, runID, stopID string, at time.Time, vehicleID string, lat, lng *float64) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE waste_run_stops SET entered_at=$4
		WHERE tenant_id=$1 AND run_id=$2 AND stop_id=$3 AND status=$5 AND entered_at IS NULL`,
		tenantID, runID, stopID, at.UTC(), waste.StopPending,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	return s.insertStopEvent(ctx, tenantID, runID, stopID, waste.EventArrived, "", vehicleID, lat, lng, "", "")
}

func (s *Service) ClearStopEntered(ctx context.Context, tenantID, runID, stopID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE waste_run_stops SET entered_at=NULL
		WHERE tenant_id=$1 AND run_id=$2 AND stop_id=$3 AND status=$4 AND entered_at IS NOT NULL`,
		tenantID, runID, stopID, waste.StopPending,
	)
	return err
}

func (s *Service) ListRunsNeedingMissSweep(ctx context.Context, beforeDate string, limit int) ([]waste.Run, error) {
	day, dateStr, err := parseRunDate(beforeDate)
	if err != nil {
		return nil, err
	}
	_ = dateStr
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	// Runs whose calendar day is strictly before beforeDate (UTC).
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id, r.tenant_id, r.route_id, COALESCE(rt.name, ''), r.vehicle_id, r.driver_id,
		       to_char(r.run_date, 'YYYY-MM-DD'), r.status, r.started_at, r.completed_at, r.notes,
		       r.created_at, r.updated_at,
		       (SELECT COUNT(*)::int FROM waste_run_stops s WHERE s.run_id=r.id AND s.tenant_id=r.tenant_id)
		FROM waste_runs r
		LEFT JOIN waste_routes rt ON rt.id = r.route_id AND rt.tenant_id = r.tenant_id
		WHERE r.run_date < $1::date AND r.status IN ($2, $3)
		ORDER BY r.run_date ASC, r.created_at ASC
		LIMIT $4`,
		day, waste.RunScheduled, waste.RunInProgress, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]waste.Run, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

func (s *Service) SweepRunMisses(ctx context.Context, tenantID, runID, reason string) (int, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return 0, err
	}
	if run.Status == waste.RunCancelled {
		return 0, nil
	}
	if reason == "" {
		reason = waste.MissReasonEndOfWindow
	}
	now := time.Now().UTC()
	if run.Status != waste.RunCompleted {
		started := run.StartedAt
		if started == nil {
			started = &now
		}
		_, err = s.Pool.Exec(ctx, `
			UPDATE waste_runs SET status=$3, started_at=COALESCE(started_at,$4), completed_at=$4, updated_at=$4
			WHERE tenant_id=$1 AND id=$2 AND status IN ($5,$6)`,
			tenantID, runID, waste.RunCompleted, now, waste.RunScheduled, waste.RunInProgress,
		)
		if err != nil {
			return 0, err
		}
		s.publish(ctx, eventbus.TypeWasteRunCompleted, tenantID, "waste.run_completed:"+runID, map[string]any{
			"runId": runID, "routeId": run.RouteID, "vehicleId": run.VehicleID, "sweep": true,
		})
		run.Status = waste.RunCompleted
		run.VehicleID = run.VehicleID
	}
	return s.createMissesForPending(ctx, run, reason)
}

func (s *Service) createMissesForPending(ctx context.Context, run waste.Run, reason string) (int, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT stop_id, seq, name FROM waste_run_stops
		WHERE tenant_id=$1 AND run_id=$2 AND status=$3
		ORDER BY seq ASC`, run.TenantID, run.ID, waste.StopPending)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type pending struct {
		stopID, name string
		seq          int
	}
	pend := make([]pending, 0)
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.stopID, &p.seq, &p.name); err != nil {
			return 0, err
		}
		pend = append(pend, p)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(pend) == 0 {
		return 0, nil
	}

	contractID := ""
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(contract_id, '') FROM waste_routes WHERE tenant_id=$1 AND id=$2`,
		run.TenantID, run.RouteID).Scan(&contractID)

	day, _, err := parseRunDate(run.RunDate)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	created := 0
	for _, p := range pend {
		missID := ids.New("wms")
		alertID := ""
		if s.Alerts != nil {
			al, err := s.Alerts.Create(ctx, alerts.Alert{
				TenantID:  run.TenantID,
				Severity:  alerts.SeverityWarning,
				Type:      waste.AlertStopMissed,
				VehicleID: run.VehicleID,
				Status:    alerts.StatusActive,
				CreatedAt: now,
				Notes:     fmt.Sprintf("Missed stop %s on run %s", p.name, run.ID),
			})
			if err == nil {
				alertID = al.ID
				s.publish(ctx, eventbus.TypeAlertCreated, run.TenantID, al.ID+":waste.stop_missed", map[string]any{
					"alertId": al.ID, "type": waste.AlertStopMissed, "vehicleId": run.VehicleID,
					"runId": run.ID, "stopId": p.stopID,
				})
			}
		}
		tag, err := s.Pool.Exec(ctx, `
			INSERT INTO waste_misses (
				id, tenant_id, run_id, stop_id, route_id, contract_id, run_date,
				stop_name, seq, reason, vehicle_id, alert_id, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7::date,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (tenant_id, run_id, stop_id) DO NOTHING`,
			missID, run.TenantID, run.ID, p.stopID, run.RouteID, contractID, day,
			p.name, p.seq, reason, run.VehicleID, alertID, now,
		)
		if err != nil {
			return created, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		created++
		s.publish(ctx, eventbus.TypeWasteStopMissed, run.TenantID, "waste.stop_missed:"+run.ID+":"+p.stopID, map[string]any{
			"runId": run.ID, "stopId": p.stopID, "routeId": run.RouteID,
			"missId": missID, "reason": reason, "alertId": alertID,
		})
	}

	if created > 0 {
		routeAlertID := ""
		if s.Alerts != nil {
			al, err := s.Alerts.Create(ctx, alerts.Alert{
				TenantID:  run.TenantID,
				Severity:  alerts.SeverityWarning,
				Type:      waste.AlertRouteIncomplete,
				VehicleID: run.VehicleID,
				Status:    alerts.StatusActive,
				CreatedAt: now,
				Notes:     fmt.Sprintf("Route incomplete: %d missed stop(s) on run %s", created, run.ID),
			})
			if err == nil {
				routeAlertID = al.ID
				s.publish(ctx, eventbus.TypeAlertCreated, run.TenantID, al.ID+":waste.route_incomplete", map[string]any{
					"alertId": al.ID, "type": waste.AlertRouteIncomplete, "vehicleId": run.VehicleID,
					"runId": run.ID, "missCount": created,
				})
			}
		}
		s.publish(ctx, eventbus.TypeWasteRouteIncomplete, run.TenantID, "waste.route_incomplete:"+run.ID, map[string]any{
			"runId": run.ID, "routeId": run.RouteID, "missCount": created, "alertId": routeAlertID,
		})
	}
	return created, nil
}

func (s *Service) insertStopEvent(ctx context.Context, tenantID, runID, stopID, eventType, verifyMethod, vehicleID string, lat, lng *float64, notes, evidenceKey string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO waste_stop_events (
			id, tenant_id, run_id, stop_id, event_type, verify_method, vehicle_id, lat, lng, evidence_object_key, notes, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		ids.New("wse"), tenantID, runID, stopID, eventType, verifyMethod, vehicleID, lat, lng, evidenceKey, notes, time.Now().UTC(),
	)
	return err
}

func (s *Service) StopEvidenceObjectKey(ctx context.Context, tenantID, runID, stopID string) (string, error) {
	if _, err := s.loadRunStop(ctx, tenantID, runID, stopID); err != nil {
		return "", err
	}
	var key string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(evidence_object_key, '') FROM waste_stop_events
		WHERE tenant_id=$1 AND run_id=$2 AND stop_id=$3 AND event_type=$4 AND evidence_object_key <> ''
		ORDER BY created_at DESC LIMIT 1`,
		tenantID, runID, stopID, waste.EventServiced,
	).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("waste stop evidence")
	}
	return key, err
}

func (s *Service) loadRunStop(ctx context.Context, tenantID, runID, stopID string) (waste.RunStop, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT rs.run_id, rs.stop_id, rs.tenant_id, rs.seq, rs.name, rs.geofence_id, rs.lat, rs.lng, rs.radius_m, rs.status, rs.serviced_at, rs.skipped_at,
		       rs.verify_method, rs.entered_at,
		       COALESCE((
		         SELECT e.evidence_object_key FROM waste_stop_events e
		         WHERE e.tenant_id=rs.tenant_id AND e.run_id=rs.run_id AND e.stop_id=rs.stop_id
		           AND e.event_type=$4 AND e.evidence_object_key <> ''
		         ORDER BY e.created_at DESC LIMIT 1
		       ), '')
		FROM waste_run_stops rs WHERE rs.tenant_id=$1 AND rs.run_id=$2 AND rs.stop_id=$3`,
		tenantID, runID, stopID, waste.EventServiced)
	st, err := scanRunStop(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return waste.RunStop{}, apperr.NotFound("waste run stop")
	}
	return st, err
}
