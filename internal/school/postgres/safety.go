package postgres

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// FindInProgressRunByVehicle returns today's in-progress run for a vehicle (S4 workers).
func (s *Service) FindInProgressRunByVehicle(ctx context.Context, tenantID, vehicleID string) (school.Run, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date::text, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		FROM school_runs
		WHERE tenant_id=$1 AND vehicle_id=$2 AND status=$3
		  AND run_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date
		ORDER BY started_at DESC NULLS LAST
		LIMIT 1`, tenantID, vehicleID, school.RunInProgress)
	r, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Run{}, false, nil
	}
	if err != nil {
		return school.Run{}, false, err
	}
	return r, true, nil
}

// ListRunRoutePoints returns ordered stop coordinates for corridor checks.
func (s *Service) ListRunRoutePoints(ctx context.Context, tenantID, runID string) ([]school.Point, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT st.lat, st.lng
		FROM school_run_stops rs
		JOIN school_stops st ON st.id = rs.stop_id AND st.tenant_id = rs.tenant_id
		WHERE rs.run_id=$1 AND rs.tenant_id=$2 AND st.lat IS NOT NULL AND st.lng IS NOT NULL
		ORDER BY rs.seq ASC`, runID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []school.Point
	for rows.Next() {
		var lat, lng float64
		if err := rows.Scan(&lat, &lng); err != nil {
			return nil, err
		}
		out = append(out, school.Point{Lat: lat, Lng: lng})
	}
	return out, rows.Err()
}

// ListRunStops returns run-stop rows ordered by seq.
func (s *Service) ListRunStops(ctx context.Context, tenantID, runID string) ([]school.RunStop, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT run_id, stop_id, tenant_id, seq, status, arrived_at, departed_at
		FROM school_run_stops WHERE run_id=$1 AND tenant_id=$2 ORDER BY seq ASC`, runID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []school.RunStop
	for rows.Next() {
		var rs school.RunStop
		if err := rows.Scan(&rs.RunID, &rs.StopID, &rs.TenantID, &rs.Seq, &rs.Status, &rs.ArrivedAt, &rs.DepartedAt); err != nil {
			return nil, err
		}
		out = append(out, rs)
	}
	return out, rows.Err()
}

// StudentBoardedOrExcused is true when the student has boarded, alighted, absent, or no_show on the run.
func (s *Service) StudentBoardedOrExcused(ctx context.Context, tenantID, runID, studentID string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM school_attendance
			WHERE tenant_id=$1 AND run_id=$2 AND student_id=$3
			  AND action IN ('board','alight','absent','no_show')
		)`, tenantID, runID, studentID).Scan(&ok)
	return ok, err
}

// MarkNoShow records a no_show attendance when missed pickup fires.
func (s *Service) MarkNoShow(ctx context.Context, tenantID, runID, studentID, stopID string) error {
	ok, err := s.StudentBoardedOrExcused(ctx, tenantID, runID, studentID)
	if err != nil || ok {
		return err
	}
	now := time.Now().UTC()
	idem := "missed:" + runID + ":" + studentID + ":" + stopID
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO school_attendance (
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,'system','missed pickup',$7,$8,$7)
		ON CONFLICT DO NOTHING`,
		ids.New("sat"), tenantID, runID, studentID, stopID, school.AttendanceNoShow, now, idem)
	if err != nil {
		if ok2, e2 := s.StudentBoardedOrExcused(ctx, tenantID, runID, studentID); e2 == nil && ok2 {
			return nil
		}
	}
	return err
}

// ListPendingPickupTargets returns expected students who have not boarded yet, with stop coords.
func (s *Service) ListPendingPickupTargets(ctx context.Context, tenantID, runID string) ([]school.PickupTarget, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT sp.student_id, st.id, st.lat, st.lng
		FROM school_run_stops rs
		JOIN school_stops st ON st.id = rs.stop_id AND st.tenant_id = rs.tenant_id
		JOIN school_stop_passengers sp ON sp.stop_id = st.id AND sp.tenant_id = st.tenant_id
		WHERE rs.run_id=$1 AND rs.tenant_id=$2
		  AND rs.status IN ('pending','arrived')
		  AND st.lat IS NOT NULL AND st.lng IS NOT NULL
		  AND NOT EXISTS (
			SELECT 1 FROM school_attendance a
			WHERE a.tenant_id=$2 AND a.run_id=$1 AND a.student_id=sp.student_id
			  AND a.action IN ('board','alight','absent','no_show')
		  )
		ORDER BY rs.seq ASC`, runID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []school.PickupTarget
	for rows.Next() {
		var t school.PickupTarget
		if err := rows.Scan(&t.StudentID, &t.StopID, &t.Lat, &t.Lng); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListGuardiansPreferringArrival returns guardian IDs with notify_arrival + notify_push.
func (s *Service) ListGuardiansPreferringArrival(ctx context.Context, tenantID, studentID string) ([]string, error) {
	return s.listGuardiansPreferring(ctx, tenantID, studentID, "notify_arrival")
}

// ListGuardiansPreferringMissed returns guardian IDs with notify_missed + notify_push.
func (s *Service) ListGuardiansPreferringMissed(ctx context.Context, tenantID, studentID string) ([]string, error) {
	return s.listGuardiansPreferring(ctx, tenantID, studentID, "notify_missed")
}

func (s *Service) listGuardiansPreferring(ctx context.Context, tenantID, studentID, col string) ([]string, error) {
	q := `
		SELECT g.id FROM school_guardians g
		JOIN school_guardian_links l ON l.guardian_id = g.id AND l.tenant_id = g.tenant_id
		WHERE g.tenant_id=$1 AND l.student_id=$2 AND g.notify_push = true AND g.` + col + ` = true`
	rows, err := s.Pool.Query(ctx, q, tenantID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListDriverUserIDs returns org user ids linked to a driver (for push subject driver_user).
func (s *Service) ListDriverUserIDs(ctx context.Context, tenantID, driverID string) ([]string, error) {
	if driverID == "" {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id FROM users u
		JOIN tenant_memberships m ON m.user_id = u.id
		WHERE m.tenant_id=$1 AND COALESCE(u.driver_id,'')=$2`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListRunStudentGuardianIDs returns guardians linked to any expected passenger on the run.
func (s *Service) ListRunStudentGuardianIDs(ctx context.Context, tenantID, runID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT l.guardian_id
		FROM school_run_stops rs
		JOIN school_stop_passengers sp ON sp.stop_id = rs.stop_id AND sp.tenant_id = rs.tenant_id
		JOIN school_guardian_links l ON l.student_id = sp.student_id AND l.tenant_id = rs.tenant_id
		WHERE rs.run_id=$1 AND rs.tenant_id=$2`, runID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListPushTokensForSubjects loads mobile push tokens for school apps.
func (s *Service) ListPushTokensForSubjects(ctx context.Context, tenantID, subjectType string, subjectIDs []string, appID string) ([]school.PushToken, error) {
	if len(subjectIDs) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, subject_type, subject_id, platform, token, app_id, created_at, updated_at
		FROM mobile_push_tokens
		WHERE tenant_id=$1 AND subject_type=$2 AND app_id=$3 AND subject_id = ANY($4)`,
		tenantID, subjectType, appID, subjectIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []school.PushToken
	for rows.Next() {
		var t school.PushToken
		if err := rows.Scan(&t.ID, &t.TenantID, &t.SubjectType, &t.SubjectID, &t.Platform, &t.Token, &t.AppID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SafetyAlertTypes are S4 (+ SOS) alert type strings.
func SafetyAlertTypes() []string {
	return []string{"school_sos", "school_missed_pickup", "school_route_deviation", "school_run_late"}
}

// ListSafetyAlerts returns recent school safety alerts for ops boards.
func (s *Service) ListSafetyAlerts(ctx context.Context, tenantID, status string, limit int) ([]school.SafetyAlert, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `
		SELECT id, severity, type, vehicle_id, status, COALESCE(notes,''), created_at, lat, lng
		FROM alerts
		WHERE tenant_id=$1 AND type = ANY($2)`
	args := []any{tenantID, SafetyAlertTypes()}
	n := 3
	if status != "" {
		q += ` AND status=$` + strconv.Itoa(n)
		args = append(args, status)
		n++
	}
	q += ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []school.SafetyAlert
	for rows.Next() {
		var a school.SafetyAlert
		var created time.Time
		if err := rows.Scan(&a.ID, &a.Severity, &a.Type, &a.VehicleID, &a.Status, &a.Notes, &created, &a.Lat, &a.Lng); err != nil {
			return nil, err
		}
		a.CreatedAt = created
		out = append(out, a)
	}
	return out, rows.Err()
}
