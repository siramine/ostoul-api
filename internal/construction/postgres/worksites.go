package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (s *Service) ListWorksites(ctx context.Context, tenantID string) ([]construction.Worksite, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT w.id, w.tenant_id, w.geofence_id, w.name, w.project_code, w.contractor,
		       w.schedule_start, w.schedule_end, w.timezone, w.active, w.notes,
		       w.created_at, w.updated_at, COALESCE(g.name, '')
		FROM construction_worksites w
		LEFT JOIN geofences g ON g.id = w.geofence_id AND g.tenant_id = w.tenant_id AND g.deleted_at IS NULL
		WHERE w.tenant_id=$1
		ORDER BY w.name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]construction.Worksite, 0)
	for rows.Next() {
		ws, err := scanWorksiteRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

func (s *Service) GetWorksite(ctx context.Context, tenantID, id string) (construction.Worksite, error) {
	ws, err := s.scanWorksite(ctx, `
		SELECT w.id, w.tenant_id, w.geofence_id, w.name, w.project_code, w.contractor,
		       w.schedule_start, w.schedule_end, w.timezone, w.active, w.notes,
		       w.created_at, w.updated_at, COALESCE(g.name, '')
		FROM construction_worksites w
		LEFT JOIN geofences g ON g.id = w.geofence_id AND g.tenant_id = w.tenant_id AND g.deleted_at IS NULL
		WHERE w.tenant_id=$1 AND w.id=$2`, tenantID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return construction.Worksite{}, apperr.NotFound("construction worksite")
	}
	return ws, err
}

func (s *Service) CreateWorksite(ctx context.Context, tenantID string, in construction.CreateWorksiteInput) (construction.Worksite, error) {
	name := strings.TrimSpace(in.Name)
	geofenceID := strings.TrimSpace(in.GeofenceID)
	if name == "" {
		return construction.Worksite{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	if geofenceID == "" {
		return construction.Worksite{}, apperr.Validation("geofenceId required", apperr.FieldIssue{Field: "geofenceId", Issue: "required"})
	}
	if err := s.ensureGeofence(ctx, tenantID, geofenceID); err != nil {
		return construction.Worksite{}, err
	}
	start, end, tz, err := normalizeSchedule(in.ScheduleStart, in.ScheduleEnd, in.Timezone)
	if err != nil {
		return construction.Worksite{}, err
	}
	now := time.Now().UTC()
	id := ids.New("cws")
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO construction_worksites (
			id, tenant_id, geofence_id, name, project_code, contractor,
			schedule_start, schedule_end, timezone, active, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,TRUE,$10,$11,$11)`,
		id, tenantID, geofenceID, name,
		strings.TrimSpace(in.ProjectCode), strings.TrimSpace(in.Contractor),
		start, end, tz, strings.TrimSpace(in.Notes), now)
	if err != nil {
		return construction.Worksite{}, err
	}
	return s.GetWorksite(ctx, tenantID, id)
}

func (s *Service) PatchWorksite(ctx context.Context, tenantID, id string, in construction.PatchWorksiteInput) (construction.Worksite, error) {
	ws, err := s.GetWorksite(ctx, tenantID, id)
	if err != nil {
		return construction.Worksite{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return construction.Worksite{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		ws.Name = n
	}
	if in.GeofenceID != nil {
		gid := strings.TrimSpace(*in.GeofenceID)
		if gid == "" {
			return construction.Worksite{}, apperr.Validation("geofenceId required", apperr.FieldIssue{Field: "geofenceId", Issue: "required"})
		}
		if err := s.ensureGeofence(ctx, tenantID, gid); err != nil {
			return construction.Worksite{}, err
		}
		ws.GeofenceID = gid
	}
	if in.ProjectCode != nil {
		ws.ProjectCode = strings.TrimSpace(*in.ProjectCode)
	}
	if in.Contractor != nil {
		ws.Contractor = strings.TrimSpace(*in.Contractor)
	}
	if in.Notes != nil {
		ws.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Active != nil {
		ws.Active = *in.Active
	}
	start, end, tz := ws.ScheduleStart, ws.ScheduleEnd, ws.Timezone
	if in.ScheduleStart != nil {
		start = *in.ScheduleStart
	}
	if in.ScheduleEnd != nil {
		end = *in.ScheduleEnd
	}
	if in.Timezone != nil {
		tz = *in.Timezone
	}
	var nerr error
	ws.ScheduleStart, ws.ScheduleEnd, ws.Timezone, nerr = normalizeSchedule(start, end, tz)
	if nerr != nil {
		return construction.Worksite{}, nerr
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE construction_worksites
		SET geofence_id=$3, name=$4, project_code=$5, contractor=$6,
		    schedule_start=$7, schedule_end=$8, timezone=$9, active=$10, notes=$11, updated_at=$12
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, ws.GeofenceID, ws.Name, ws.ProjectCode, ws.Contractor,
		ws.ScheduleStart, ws.ScheduleEnd, ws.Timezone, ws.Active, ws.Notes, now)
	if err != nil {
		return construction.Worksite{}, err
	}
	return s.GetWorksite(ctx, tenantID, id)
}

func (s *Service) CreateAssignment(ctx context.Context, tenantID string, in construction.CreateAssignmentInput) (construction.Assignment, error) {
	worksiteID := strings.TrimSpace(in.WorksiteID)
	vehicleID := strings.TrimSpace(in.VehicleID)
	if worksiteID == "" {
		return construction.Assignment{}, apperr.Validation("worksiteId required", apperr.FieldIssue{Field: "worksiteId", Issue: "required"})
	}
	if vehicleID == "" {
		return construction.Assignment{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	if _, err := s.GetWorksite(ctx, tenantID, worksiteID); err != nil {
		return construction.Assignment{}, err
	}
	var exists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		vehicleID, tenantID).Scan(&exists); err != nil {
		return construction.Assignment{}, err
	}
	if !exists {
		return construction.Assignment{}, apperr.NotFound("vehicle")
	}
	starts := in.StartsAt.UTC()
	if starts.IsZero() {
		starts = time.Now().UTC()
	}
	var ends any
	if in.EndsAt != nil {
		e := in.EndsAt.UTC()
		if !e.IsZero() && e.Before(starts) {
			return construction.Assignment{}, apperr.Validation("endsAt before startsAt", apperr.FieldIssue{Field: "endsAt", Issue: "must be after startsAt"})
		}
		ends = e
	}
	now := time.Now().UTC()
	id := ids.New("cas")
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO construction_assignments (
			id, tenant_id, worksite_id, vehicle_id, starts_at, ends_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$7)`,
		id, tenantID, worksiteID, vehicleID, starts, ends, now)
	if err != nil {
		return construction.Assignment{}, err
	}
	return s.getAssignment(ctx, tenantID, id)
}

func (s *Service) ListAssignments(ctx context.Context, tenantID string, opts construction.ListAssignmentsOpts) ([]construction.Assignment, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args := []any{tenantID}
	q := `
		SELECT a.id, a.tenant_id, a.worksite_id, a.vehicle_id, a.starts_at, a.ends_at, a.created_at, a.updated_at,
		       COALESCE(v.plate, ''), COALESCE(w.name, '')
		FROM construction_assignments a
		LEFT JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		LEFT JOIN construction_worksites w ON w.id = a.worksite_id AND w.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1`
	n := 2
	if opts.WorksiteID != "" {
		args = append(args, opts.WorksiteID)
		q += ` AND a.worksite_id=$` + itoa(n)
		n++
	}
	if opts.VehicleID != "" {
		args = append(args, opts.VehicleID)
		q += ` AND a.vehicle_id=$` + itoa(n)
		n++
	}
	if opts.ActiveAt != nil {
		at := opts.ActiveAt.UTC()
		args = append(args, at)
		q += ` AND a.starts_at <= $` + itoa(n) + ` AND (a.ends_at IS NULL OR a.ends_at > $` + itoa(n) + `)`
		n++
	}
	args = append(args, limit)
	q += ` ORDER BY a.starts_at DESC LIMIT $` + itoa(n)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]construction.Assignment, 0)
	for rows.Next() {
		a, err := scanAssignmentRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) FindActiveAssignment(ctx context.Context, tenantID, vehicleID string, at time.Time) (construction.ActiveAssignment, bool, error) {
	at = at.UTC()
	row := s.Pool.QueryRow(ctx, `
		SELECT a.id, a.tenant_id, a.worksite_id, a.vehicle_id, a.starts_at, a.ends_at, a.created_at, a.updated_at,
		       COALESCE(v.plate, ''), COALESCE(w.name, ''),
		       w.geofence_id, w.schedule_start, w.schedule_end, w.timezone, w.active
		FROM construction_assignments a
		JOIN construction_worksites w ON w.id = a.worksite_id AND w.tenant_id = a.tenant_id
		LEFT JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.vehicle_id=$2
		  AND a.starts_at <= $3 AND (a.ends_at IS NULL OR a.ends_at > $3)
		  AND w.active = TRUE
		ORDER BY a.starts_at DESC
		LIMIT 1`, tenantID, vehicleID, at)
	var a construction.ActiveAssignment
	var ends sql.NullTime
	err := row.Scan(
		&a.ID, &a.TenantID, &a.WorksiteID, &a.VehicleID, &a.StartsAt, &ends, &a.CreatedAt, &a.UpdatedAt,
		&a.Plate, &a.SiteName, &a.GeofenceID, &a.ScheduleStart, &a.ScheduleEnd, &a.Timezone, &a.SiteActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return construction.ActiveAssignment{}, false, nil
	}
	if err != nil {
		return construction.ActiveAssignment{}, false, err
	}
	if ends.Valid {
		t := ends.Time.UTC()
		a.EndsAt = &t
	}
	a.StartsAt = a.StartsAt.UTC()
	a.CreatedAt = a.CreatedAt.UTC()
	a.UpdatedAt = a.UpdatedAt.UTC()
	return a, true, nil
}

func (s *Service) ListMovementEvents(ctx context.Context, tenantID string, opts construction.ListMovementOpts) ([]construction.MovementEvent, error) {
	from, to := opts.From, opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.AddDate(0, 0, -30)
	}
	limit := opts.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args := []any{tenantID, from.UTC(), to.UTC()}
	q := `
		SELECT e.id, e.tenant_id, e.vehicle_id, e.worksite_id, e.geofence_id, e.assignment_id,
		       e.kind, e.status, e.lat, e.lng, e.detail, e.alert_id, e.dedupe_key,
		       e.occurred_at, e.acked_at, e.acked_by, e.created_at,
		       COALESCE(v.plate, ''), COALESCE(w.name, '')
		FROM construction_movement_events e
		LEFT JOIN vehicles v ON v.id = e.vehicle_id AND v.tenant_id = e.tenant_id
		LEFT JOIN construction_worksites w ON w.id = e.worksite_id AND w.tenant_id = e.tenant_id
		WHERE e.tenant_id=$1 AND e.occurred_at >= $2 AND e.occurred_at <= $3`
	n := 4
	if opts.VehicleID != "" {
		args = append(args, opts.VehicleID)
		q += ` AND e.vehicle_id=$` + itoa(n)
		n++
	}
	if opts.WorksiteID != "" {
		args = append(args, opts.WorksiteID)
		q += ` AND e.worksite_id=$` + itoa(n)
		n++
	}
	if opts.Kind != "" {
		args = append(args, opts.Kind)
		q += ` AND e.kind=$` + itoa(n)
		n++
	}
	if opts.Status != "" {
		args = append(args, opts.Status)
		q += ` AND e.status=$` + itoa(n)
		n++
	}
	args = append(args, limit)
	q += ` ORDER BY e.occurred_at DESC LIMIT $` + itoa(n)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]construction.MovementEvent, 0)
	for rows.Next() {
		e, err := scanMovementRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) AckMovementEvent(ctx context.Context, tenantID, id, userID string) (construction.MovementEvent, error) {
	now := time.Now().UTC()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE construction_movement_events
		SET status='acked', acked_at=$3, acked_by=$4
		WHERE tenant_id=$1 AND id=$2 AND status='open'`,
		tenantID, id, now, strings.TrimSpace(userID))
	if err != nil {
		return construction.MovementEvent{}, err
	}
	if tag.RowsAffected() == 0 {
		// May already be acked or missing — return current or 404.
		e, err := s.getMovement(ctx, tenantID, id)
		if err != nil {
			return construction.MovementEvent{}, err
		}
		return e, nil
	}
	return s.getMovement(ctx, tenantID, id)
}

func (s *Service) RecordMovementEvent(ctx context.Context, tenantID string, in construction.RecordMovementInput) (construction.MovementEvent, bool, error) {
	dedupe := strings.TrimSpace(in.DedupeKey)
	if dedupe == "" {
		return construction.MovementEvent{}, false, apperr.Validation("dedupeKey required", apperr.FieldIssue{Field: "dedupeKey", Issue: "required"})
	}
	kind := strings.TrimSpace(in.Kind)
	switch kind {
	case construction.KindAfterHoursMovement, construction.KindUnauthorizedSiteExit:
	default:
		return construction.MovementEvent{}, false, apperr.Validation("invalid kind", apperr.FieldIssue{Field: "kind", Issue: "invalid"})
	}
	at := in.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	detail := in.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	raw, _ := json.Marshal(detail)
	id := ids.New("cme")
	now := time.Now().UTC()
	var lat, lng any
	if in.Lat != nil {
		lat = *in.Lat
	}
	if in.Lng != nil {
		lng = *in.Lng
	}
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO construction_movement_events (
			id, tenant_id, vehicle_id, worksite_id, geofence_id, assignment_id,
			kind, status, lat, lng, detail, alert_id, dedupe_key, occurred_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,'open',$8,$9,$10::jsonb,$11,$12,$13,$14)
		ON CONFLICT (tenant_id, dedupe_key) DO NOTHING`,
		id, tenantID, in.VehicleID, in.WorksiteID, in.GeofenceID, in.AssignmentID,
		kind, lat, lng, string(raw), strings.TrimSpace(in.AlertID), dedupe, at, now)
	if err != nil {
		return construction.MovementEvent{}, false, err
	}
	if tag.RowsAffected() == 0 {
		e, err := s.getMovementByDedupe(ctx, tenantID, dedupe)
		return e, false, err
	}
	e, err := s.getMovement(ctx, tenantID, id)
	return e, true, err
}

func (s *Service) AttachMovementAlert(ctx context.Context, tenantID, eventID, alertID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE construction_movement_events SET alert_id=$3
		WHERE tenant_id=$1 AND id=$2`, tenantID, eventID, alertID)
	return err
}

func (s *Service) ensureGeofence(ctx context.Context, tenantID, geofenceID string) error {
	var exists bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM geofences
			WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL
		)`, geofenceID, tenantID).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return apperr.NotFound("geofence")
	}
	return nil
}

func normalizeSchedule(start, end, tz string) (string, string, string, error) {
	ns, err := construction.NormalizeScheduleHHMM(start)
	if err != nil {
		return "", "", "", apperr.Validation("invalid scheduleStart", apperr.FieldIssue{Field: "scheduleStart", Issue: "must be HH:MM"})
	}
	ne, err := construction.NormalizeScheduleHHMM(end)
	if err != nil {
		return "", "", "", apperr.Validation("invalid scheduleEnd", apperr.FieldIssue{Field: "scheduleEnd", Issue: "must be HH:MM"})
	}
	if ns == "" {
		ns = "07:00"
	}
	if ne == "" {
		ne = "18:00"
	}
	tz = strings.TrimSpace(tz)
	if tz == "" {
		tz = "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "", "", "", apperr.Validation("invalid timezone", apperr.FieldIssue{Field: "timezone", Issue: "unknown IANA timezone"})
	}
	return ns, ne, tz, nil
}

func (s *Service) getAssignment(ctx context.Context, tenantID, id string) (construction.Assignment, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT a.id, a.tenant_id, a.worksite_id, a.vehicle_id, a.starts_at, a.ends_at, a.created_at, a.updated_at,
		       COALESCE(v.plate, ''), COALESCE(w.name, '')
		FROM construction_assignments a
		LEFT JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
		LEFT JOIN construction_worksites w ON w.id = a.worksite_id AND w.tenant_id = a.tenant_id
		WHERE a.tenant_id=$1 AND a.id=$2`, tenantID, id)
	a, err := scanAssignmentQuerier(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return construction.Assignment{}, apperr.NotFound("construction assignment")
	}
	return a, err
}

func (s *Service) getMovement(ctx context.Context, tenantID, id string) (construction.MovementEvent, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT e.id, e.tenant_id, e.vehicle_id, e.worksite_id, e.geofence_id, e.assignment_id,
		       e.kind, e.status, e.lat, e.lng, e.detail, e.alert_id, e.dedupe_key,
		       e.occurred_at, e.acked_at, e.acked_by, e.created_at,
		       COALESCE(v.plate, ''), COALESCE(w.name, '')
		FROM construction_movement_events e
		LEFT JOIN vehicles v ON v.id = e.vehicle_id AND v.tenant_id = e.tenant_id
		LEFT JOIN construction_worksites w ON w.id = e.worksite_id AND w.tenant_id = e.tenant_id
		WHERE e.tenant_id=$1 AND e.id=$2`, tenantID, id)
	e, err := scanMovementQuerier(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return construction.MovementEvent{}, apperr.NotFound("construction movement event")
	}
	return e, err
}

func (s *Service) getMovementByDedupe(ctx context.Context, tenantID, dedupe string) (construction.MovementEvent, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT e.id, e.tenant_id, e.vehicle_id, e.worksite_id, e.geofence_id, e.assignment_id,
		       e.kind, e.status, e.lat, e.lng, e.detail, e.alert_id, e.dedupe_key,
		       e.occurred_at, e.acked_at, e.acked_by, e.created_at,
		       COALESCE(v.plate, ''), COALESCE(w.name, '')
		FROM construction_movement_events e
		LEFT JOIN vehicles v ON v.id = e.vehicle_id AND v.tenant_id = e.tenant_id
		LEFT JOIN construction_worksites w ON w.id = e.worksite_id AND w.tenant_id = e.tenant_id
		WHERE e.tenant_id=$1 AND e.dedupe_key=$2`, tenantID, dedupe)
	return scanMovementQuerier(row)
}

func (s *Service) scanWorksite(ctx context.Context, q string, args ...any) (construction.Worksite, error) {
	return scanWorksiteQuerier(s.Pool.QueryRow(ctx, q, args...))
}

func scanWorksiteRow(rows rowScanner) (construction.Worksite, error) {
	return scanWorksiteQuerier(rows)
}

func scanWorksiteQuerier(row scannable) (construction.Worksite, error) {
	var w construction.Worksite
	err := row.Scan(
		&w.ID, &w.TenantID, &w.GeofenceID, &w.Name, &w.ProjectCode, &w.Contractor,
		&w.ScheduleStart, &w.ScheduleEnd, &w.Timezone, &w.Active, &w.Notes,
		&w.CreatedAt, &w.UpdatedAt, &w.GeofenceName,
	)
	if err != nil {
		return construction.Worksite{}, err
	}
	w.CreatedAt = w.CreatedAt.UTC()
	w.UpdatedAt = w.UpdatedAt.UTC()
	return w, nil
}

func scanAssignmentRow(rows rowScanner) (construction.Assignment, error) {
	return scanAssignmentQuerier(rows)
}

func scanAssignmentQuerier(row scannable) (construction.Assignment, error) {
	var a construction.Assignment
	var ends sql.NullTime
	err := row.Scan(
		&a.ID, &a.TenantID, &a.WorksiteID, &a.VehicleID, &a.StartsAt, &ends, &a.CreatedAt, &a.UpdatedAt,
		&a.Plate, &a.SiteName,
	)
	if err != nil {
		return construction.Assignment{}, err
	}
	if ends.Valid {
		t := ends.Time.UTC()
		a.EndsAt = &t
	}
	a.StartsAt = a.StartsAt.UTC()
	a.CreatedAt = a.CreatedAt.UTC()
	a.UpdatedAt = a.UpdatedAt.UTC()
	return a, nil
}

func scanMovementRow(rows rowScanner) (construction.MovementEvent, error) {
	return scanMovementQuerier(rows)
}

func scanMovementQuerier(row scannable) (construction.MovementEvent, error) {
	var e construction.MovementEvent
	var lat, lng sql.NullFloat64
	var acked sql.NullTime
	var detail []byte
	err := row.Scan(
		&e.ID, &e.TenantID, &e.VehicleID, &e.WorksiteID, &e.GeofenceID, &e.AssignmentID,
		&e.Kind, &e.Status, &lat, &lng, &detail, &e.AlertID, &e.DedupeKey,
		&e.OccurredAt, &acked, &e.AckedBy, &e.CreatedAt, &e.Plate, &e.SiteName,
	)
	if err != nil {
		return construction.MovementEvent{}, err
	}
	if lat.Valid {
		v := lat.Float64
		e.Lat = &v
	}
	if lng.Valid {
		v := lng.Float64
		e.Lng = &v
	}
	if acked.Valid {
		t := acked.Time.UTC()
		e.AckedAt = &t
	}
	if len(detail) > 0 {
		_ = json.Unmarshal(detail, &e.Detail)
	}
	e.OccurredAt = e.OccurredAt.UTC()
	e.CreatedAt = e.CreatedAt.UTC()
	return e, nil
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
