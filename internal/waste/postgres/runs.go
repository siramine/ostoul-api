package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func parseRunDate(raw string) (time.Time, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		d := time.Now().UTC()
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		return day, day.Format("2006-01-02"), nil
	}
	day, err := time.ParseInLocation("2006-01-02", raw, time.UTC)
	if err != nil {
		return time.Time{}, "", apperr.Validation("date must be YYYY-MM-DD", apperr.FieldIssue{Field: "date", Issue: "invalid"})
	}
	return day, day.Format("2006-01-02"), nil
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           typ,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: idem,
		Producer:       "waste",
		Payload:        payload,
	})
}

func (s *Service) GenerateRuns(ctx context.Context, tenantID string, in waste.GenerateRunsInput) ([]waste.Run, error) {
	day, dateStr, err := parseRunDate(in.Date)
	if err != nil {
		return nil, err
	}
	routes, err := s.ListRoutes(ctx, tenantID, waste.RouteListFilter{})
	if err != nil {
		return nil, err
	}
	want := map[string]struct{}{}
	for _, id := range in.RouteIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			want[id] = struct{}{}
		}
	}
	filterIDs := len(want) > 0
	out := make([]waste.Run, 0)
	for _, rt := range routes {
		if !rt.Active {
			continue
		}
		if filterIDs {
			if _, ok := want[rt.ID]; !ok {
				continue
			}
		}
		if !waste.RouteRunsOn(rt.WeekdayMask, day) {
			continue
		}
		run, err := s.ensureRunForRoute(ctx, tenantID, rt, day, dateStr)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, nil
}

func (s *Service) ensureRunForRoute(ctx context.Context, tenantID string, rt waste.Route, day time.Time, dateStr string) (waste.Run, error) {
	existing, err := s.loadRunByRouteDate(ctx, tenantID, rt.ID, dateStr)
	if err == nil {
		return existing, nil
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeNotFound {
		return waste.Run{}, err
	}

	stops, err := s.ListStops(ctx, tenantID, rt.ID)
	if err != nil {
		return waste.Run{}, err
	}
	now := time.Now().UTC()
	runID := ids.New("wrn")
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return waste.Run{}, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO waste_runs (
			id, tenant_id, route_id, vehicle_id, driver_id, run_date, status,
			notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6::date,$7,'',$8,$8)
		ON CONFLICT (tenant_id, route_id, run_date) DO NOTHING`,
		runID, tenantID, rt.ID, rt.DefaultVehicleID, rt.DefaultDriverID, day, waste.RunScheduled, now,
	)
	if err != nil {
		return waste.Run{}, err
	}

	var insertedID string
	err = tx.QueryRow(ctx, `
		SELECT id FROM waste_runs WHERE tenant_id=$1 AND route_id=$2 AND run_date=$3::date`,
		tenantID, rt.ID, day).Scan(&insertedID)
	if err != nil {
		return waste.Run{}, err
	}
	if insertedID != runID {
		if err := tx.Commit(ctx); err != nil {
			return waste.Run{}, err
		}
		return s.loadRun(ctx, tenantID, insertedID)
	}

	for _, st := range stops {
		if _, err := tx.Exec(ctx, `
			INSERT INTO waste_run_stops (
				run_id, stop_id, tenant_id, seq, name, geofence_id, lat, lng, radius_m, status
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			runID, st.ID, tenantID, st.Seq, st.Name, st.GeofenceID, st.Lat, st.Lng, st.RadiusM, waste.StopPending,
		); err != nil {
			return waste.Run{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return waste.Run{}, err
	}
	return s.loadRun(ctx, tenantID, runID)
}

func (s *Service) ListRuns(ctx context.Context, tenantID string, f waste.RunListFilter) ([]waste.Run, error) {
	day, dateStr, err := parseRunDate(f.Date)
	if err != nil {
		return nil, err
	}
	_ = dateStr
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `
		SELECT r.id, r.tenant_id, r.route_id, COALESCE(rt.name, ''), r.vehicle_id, r.driver_id,
		       to_char(r.run_date, 'YYYY-MM-DD'), r.status, r.started_at, r.completed_at, r.notes,
		       r.created_at, r.updated_at,
		       (SELECT COUNT(*)::int FROM waste_run_stops s WHERE s.run_id=r.id AND s.tenant_id=r.tenant_id)
		FROM waste_runs r
		LEFT JOIN waste_routes rt ON rt.id = r.route_id AND rt.tenant_id = r.tenant_id
		WHERE r.tenant_id=$1 AND r.run_date=$2::date`
	args := []any{tenantID, day}
	n := 3
	if st := waste.NormalizeRunStatus(f.Status); st != "" {
		q += fmt.Sprintf(` AND r.status=$%d`, n)
		args = append(args, st)
		n++
	}
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND r.route_id=$%d`, n)
		args = append(args, rid)
		n++
	}
	if did := strings.TrimSpace(f.DriverID); did != "" {
		q += fmt.Sprintf(` AND r.driver_id=$%d`, n)
		args = append(args, did)
		n++
	}
	q += fmt.Sprintf(` ORDER BY rt.name ASC NULLS LAST, r.created_at ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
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

func (s *Service) GetRun(ctx context.Context, tenantID, id string) (waste.Run, error) {
	return s.loadRun(ctx, tenantID, id)
}

func (s *Service) PatchRun(ctx context.Context, tenantID, id string, in waste.PatchRunInput) (waste.Run, error) {
	run, err := s.loadRun(ctx, tenantID, id)
	if err != nil {
		return waste.Run{}, err
	}
	now := time.Now().UTC()
	if in.VehicleID != nil {
		run.VehicleID = strings.TrimSpace(*in.VehicleID)
	}
	if in.DriverID != nil {
		run.DriverID = strings.TrimSpace(*in.DriverID)
	}
	if in.Notes != nil {
		run.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Status != nil {
		st := waste.NormalizeRunStatus(*in.Status)
		if st == "" {
			return waste.Run{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
		}
		if err := validateAdminRunTransition(run.Status, st); err != nil {
			return waste.Run{}, err
		}
		run.Status = st
		switch st {
		case waste.RunInProgress:
			if run.StartedAt == nil {
				run.StartedAt = &now
			}
		case waste.RunCompleted:
			if run.StartedAt == nil {
				run.StartedAt = &now
			}
			run.CompletedAt = &now
		}
	}
	run.UpdatedAt = now
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_runs SET vehicle_id=$3, driver_id=$4, notes=$5, status=$6,
			started_at=$7, completed_at=$8, updated_at=$9
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, run.VehicleID, run.DriverID, run.Notes, run.Status,
		run.StartedAt, run.CompletedAt, now,
	)
	if err != nil {
		return waste.Run{}, err
	}
	if in.Status != nil {
		switch run.Status {
		case waste.RunInProgress:
			s.publish(ctx, eventbus.TypeWasteRunStarted, tenantID, "waste.run_started:"+id, map[string]any{
				"runId": id, "routeId": run.RouteID, "vehicleId": run.VehicleID, "driverId": run.DriverID,
			})
		case waste.RunCompleted:
			s.publish(ctx, eventbus.TypeWasteRunCompleted, tenantID, "waste.run_completed:"+id, map[string]any{
				"runId": id, "routeId": run.RouteID, "vehicleId": run.VehicleID,
			})
			_, _ = s.createMissesForPending(ctx, run, waste.MissReasonPendingAtComplete)
		}
	}
	return s.loadRun(ctx, tenantID, id)
}

func validateAdminRunTransition(from, to string) error {
	if from == to {
		return nil
	}
	switch from {
	case waste.RunScheduled:
		if to == waste.RunInProgress || to == waste.RunCancelled {
			return nil
		}
	case waste.RunInProgress:
		if to == waste.RunCompleted || to == waste.RunCancelled {
			return nil
		}
	case waste.RunCompleted, waste.RunCancelled:
		return apperr.Conflict(fmt.Sprintf("cannot change status from %s", from))
	}
	return apperr.Conflict(fmt.Sprintf("cannot transition run from %s to %s", from, to))
}

func (s *Service) StartRun(ctx context.Context, tenantID, id string) (waste.Run, error) {
	run, err := s.loadRun(ctx, tenantID, id)
	if err != nil {
		return waste.Run{}, err
	}
	if run.Status == waste.RunInProgress {
		return run, nil
	}
	if run.Status != waste.RunScheduled {
		return waste.Run{}, apperr.Conflict(fmt.Sprintf("cannot start run in status %s", run.Status))
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_runs SET status=$3, started_at=$4, updated_at=$4 WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, waste.RunInProgress, now,
	)
	if err != nil {
		return waste.Run{}, err
	}
	s.publish(ctx, eventbus.TypeWasteRunStarted, tenantID, "waste.run_started:"+id, map[string]any{
		"runId": id, "routeId": run.RouteID, "vehicleId": run.VehicleID, "driverId": run.DriverID,
	})
	return s.loadRun(ctx, tenantID, id)
}

func (s *Service) CompleteRun(ctx context.Context, tenantID, id string) (waste.Run, error) {
	run, err := s.loadRun(ctx, tenantID, id)
	if err != nil {
		return waste.Run{}, err
	}
	if run.Status == waste.RunCompleted {
		return run, nil
	}
	if run.Status != waste.RunInProgress {
		return waste.Run{}, apperr.Conflict(fmt.Sprintf("cannot complete run in status %s", run.Status))
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_runs SET status=$3, completed_at=$4, updated_at=$4 WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, waste.RunCompleted, now,
	)
	if err != nil {
		return waste.Run{}, err
	}
	s.publish(ctx, eventbus.TypeWasteRunCompleted, tenantID, "waste.run_completed:"+id, map[string]any{
		"runId": id, "routeId": run.RouteID, "vehicleId": run.VehicleID,
	})
	run.Status = waste.RunCompleted
	run.CompletedAt = &now
	_, _ = s.createMissesForPending(ctx, run, waste.MissReasonPendingAtComplete)
	return s.loadRun(ctx, tenantID, id)
}

func (s *Service) GetRunProgress(ctx context.Context, tenantID, id string) (waste.RunProgress, error) {
	run, err := s.loadRun(ctx, tenantID, id)
	if err != nil {
		return waste.RunProgress{}, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT rs.run_id, rs.stop_id, rs.tenant_id, rs.seq, rs.name, rs.geofence_id, rs.lat, rs.lng, rs.radius_m, rs.status, rs.serviced_at, rs.skipped_at,
		       rs.verify_method, rs.entered_at,
		       COALESCE((
		         SELECT e.evidence_object_key FROM waste_stop_events e
		         WHERE e.tenant_id=rs.tenant_id AND e.run_id=rs.run_id AND e.stop_id=rs.stop_id
		           AND e.event_type=$3 AND e.evidence_object_key <> ''
		         ORDER BY e.created_at DESC LIMIT 1
		       ), '')
		FROM waste_run_stops rs WHERE rs.tenant_id=$1 AND rs.run_id=$2
		ORDER BY rs.seq ASC, rs.name ASC`, tenantID, id, waste.EventServiced)
	if err != nil {
		return waste.RunProgress{}, err
	}
	defer rows.Close()
	stops := make([]waste.RunStop, 0)
	pending, serviced, skipped := 0, 0, 0
	for rows.Next() {
		st, err := scanRunStop(rows)
		if err != nil {
			return waste.RunProgress{}, err
		}
		stops = append(stops, st)
		switch st.Status {
		case waste.StopServiced:
			serviced++
		case waste.StopSkipped:
			skipped++
		default:
			pending++
		}
	}
	if err := rows.Err(); err != nil {
		return waste.RunProgress{}, err
	}
	return waste.RunProgress{
		Run: run, Stops: stops, Total: len(stops),
		Pending: pending, Serviced: serviced, Skipped: skipped,
	}, nil
}

func (s *Service) loadRun(ctx context.Context, tenantID, id string) (waste.Run, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT r.id, r.tenant_id, r.route_id, COALESCE(rt.name, ''), r.vehicle_id, r.driver_id,
		       to_char(r.run_date, 'YYYY-MM-DD'), r.status, r.started_at, r.completed_at, r.notes,
		       r.created_at, r.updated_at,
		       (SELECT COUNT(*)::int FROM waste_run_stops s WHERE s.run_id=r.id AND s.tenant_id=r.tenant_id)
		FROM waste_runs r
		LEFT JOIN waste_routes rt ON rt.id = r.route_id AND rt.tenant_id = r.tenant_id
		WHERE r.tenant_id=$1 AND r.id=$2`, tenantID, id)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return waste.Run{}, apperr.NotFound("waste run")
	}
	return run, err
}

func (s *Service) loadRunByRouteDate(ctx context.Context, tenantID, routeID, dateStr string) (waste.Run, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT r.id, r.tenant_id, r.route_id, COALESCE(rt.name, ''), r.vehicle_id, r.driver_id,
		       to_char(r.run_date, 'YYYY-MM-DD'), r.status, r.started_at, r.completed_at, r.notes,
		       r.created_at, r.updated_at,
		       (SELECT COUNT(*)::int FROM waste_run_stops s WHERE s.run_id=r.id AND s.tenant_id=r.tenant_id)
		FROM waste_runs r
		LEFT JOIN waste_routes rt ON rt.id = r.route_id AND rt.tenant_id = r.tenant_id
		WHERE r.tenant_id=$1 AND r.route_id=$2 AND r.run_date=$3::date`, tenantID, routeID, dateStr)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return waste.Run{}, apperr.NotFound("waste run")
	}
	return run, err
}

func scanRun(row scannable) (waste.Run, error) {
	var r waste.Run
	err := row.Scan(
		&r.ID, &r.TenantID, &r.RouteID, &r.RouteName, &r.VehicleID, &r.DriverID,
		&r.RunDate, &r.Status, &r.StartedAt, &r.CompletedAt, &r.Notes,
		&r.CreatedAt, &r.UpdatedAt, &r.StopCount,
	)
	return r, err
}

func scanRunStop(row scannable) (waste.RunStop, error) {
	var st waste.RunStop
	err := row.Scan(
		&st.RunID, &st.StopID, &st.TenantID, &st.Seq, &st.Name, &st.GeofenceID,
		&st.Lat, &st.Lng, &st.RadiusM, &st.Status, &st.ServicedAt, &st.SkippedAt,
		&st.VerifyMethod, &st.EnteredAt, &st.EvidenceObjectKey,
	)
	return st, err
}
