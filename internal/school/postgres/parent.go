package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (s *Service) ParentMe(ctx context.Context, tenantID, guardianID string) (school.ParentMe, error) {
	g, err := s.loadGuardian(ctx, tenantID, guardianID)
	if err != nil {
		return school.ParentMe{}, err
	}
	students, err := s.ListParentStudents(ctx, tenantID, guardianID)
	if err != nil {
		return school.ParentMe{}, err
	}
	return school.ParentMe{
		Guardian:    g,
		Students:    students,
		Preferences: school.PreferencesFromGuardian(g),
	}, nil
}

func (s *Service) ListParentStudents(ctx context.Context, tenantID, guardianID string) ([]school.ParentStudent, error) {
	if _, err := s.loadGuardian(ctx, tenantID, guardianID); err != nil {
		return nil, err
	}
	links, err := s.ListGuardianStudents(ctx, tenantID, guardianID)
	if err != nil {
		return nil, err
	}
	out := make([]school.ParentStudent, 0, len(links))
	for _, l := range links {
		st, err := s.loadStudent(ctx, tenantID, l.StudentID)
		if err != nil {
			continue
		}
		out = append(out, school.ParentStudent{
			ID:             st.ID,
			DisplayName:    school.DisplayName(st.FirstName, st.LastName),
			FirstName:      st.FirstName,
			LastName:       st.LastName,
			Grade:          st.Grade,
			ClassName:      st.ClassName,
			Status:         st.Status,
			Relationship:   l.Relationship,
			PrimaryContact: l.PrimaryContact,
		})
	}
	return out, nil
}

func (s *Service) requireGuardianStudent(ctx context.Context, tenantID, guardianID, studentID string) error {
	studentID = strings.TrimSpace(studentID)
	if studentID == "" {
		return apperr.NotFound("school student")
	}
	links, err := s.ListGuardianStudents(ctx, tenantID, guardianID)
	if err != nil {
		return err
	}
	for _, l := range links {
		if l.StudentID == studentID {
			return nil
		}
	}
	return apperr.NotFound("school student")
}

func (s *Service) GetParentStudentToday(ctx context.Context, tenantID, guardianID, studentID, date string) (school.ParentToday, error) {
	if err := s.requireGuardianStudent(ctx, tenantID, guardianID, studentID); err != nil {
		return school.ParentToday{}, err
	}
	_, dateStr, err := parseRunDate(date)
	if err != nil {
		return school.ParentToday{}, err
	}
	out := school.ParentToday{StudentID: studentID, Date: dateStr, Attendance: &school.ParentAttendanceSnap{Status: "waiting"}}

	stop, err := s.findStudentStop(ctx, tenantID, studentID)
	if err != nil {
		return school.ParentToday{}, err
	}
	if stop != nil {
		out.Stop = &school.ParentStop{
			ID: stop.ID, Name: stop.Name, Kind: "stop", Lat: stop.Lat, Lng: stop.Lng, Seq: stop.Seq,
		}
		run, rerr := s.findRunForStudentDate(ctx, tenantID, studentID, dateStr, stop.RouteID)
		if rerr != nil {
			return school.ParentToday{}, rerr
		}
		if run != nil {
			out.RunID = run.ID
			out.RunStatus = run.Status
			if rt, err := s.loadRoute(ctx, tenantID, run.RouteID); err == nil {
				out.Route = &school.RouteBrief{ID: rt.ID, Name: rt.Name, Code: rt.Code}
			}
			snap := s.latestAttendanceSnap(ctx, tenantID, run.ID, studentID)
			out.Attendance = &snap
		}
	}
	return out, nil
}

func (s *Service) GetParentStudentLive(ctx context.Context, tenantID, guardianID, studentID string) (school.ParentLive, error) {
	if err := s.requireGuardianStudent(ctx, tenantID, guardianID, studentID); err != nil {
		return school.ParentLive{}, err
	}
	settings, err := s.GetSettings(ctx, tenantID)
	if err != nil {
		return school.ParentLive{}, err
	}
	precision := settings.PrecisionM
	if precision <= 0 {
		precision = school.DefaultPrecisionM
	}

	out := school.ParentLive{StudentID: studentID, Attendance: &school.ParentAttendanceSnap{Status: "waiting"}}
	stop, err := s.findStudentStop(ctx, tenantID, studentID)
	if err != nil {
		return school.ParentLive{}, err
	}
	if stop != nil {
		out.Target = &school.ParentStop{
			ID: stop.ID, Name: stop.Name, Kind: "stop", Lat: stop.Lat, Lng: stop.Lng, Seq: stop.Seq,
		}
	}

	_, dateStr, err := parseRunDate("")
	if err != nil {
		return school.ParentLive{}, err
	}
	routeID := ""
	if stop != nil {
		routeID = stop.RouteID
	}
	run, err := s.findRunForStudentDate(ctx, tenantID, studentID, dateStr, routeID)
	if err != nil {
		return school.ParentLive{}, err
	}
	if run != nil {
		out.RunID = run.ID
		out.RunStatus = run.Status
		snap := s.latestAttendanceSnap(ctx, tenantID, run.ID, studentID)
		out.Attendance = &snap

		if run.VehicleID != "" && s.Positions != nil {
			pos, perr := s.Positions.LatestForVehicle(ctx, tenantID, run.VehicleID)
			if perr == nil {
				slat, slng := trackinglinks.SnapCoordinate(pos.Lat, pos.Lng, precision)
				updated := pos.RecordedAt
				if updated.IsZero() {
					updated = pos.ReceivedAt
				}
				out.Vehicle = &school.ParentLiveVehicle{
					Lat: slat, Lng: slng, UpdatedAt: updated, PrecisionM: precision,
				}
				if out.Target != nil && out.Target.Lat != nil && out.Target.Lng != nil {
					dist := school.HaversineM(slat, slng, *out.Target.Lat, *out.Target.Lng)
					out.DistanceM = &dist
					speed := pos.SpeedKmh
					if speed < 5 {
						speed = 20 // assume urban bus when stalled / no speed
					}
					etaSec := dist / (speed * 1000.0 / 3600.0)
					eta := time.Now().UTC().Add(time.Duration(etaSec) * time.Second)
					out.EtaAt = &eta
				}
			}
		}
	}
	return out, nil
}

func (s *Service) ListParentStudentAttendance(ctx context.Context, tenantID, guardianID, studentID string, f school.ParentAttendanceFilter) ([]school.Attendance, error) {
	if err := s.requireGuardianStudent(ctx, tenantID, guardianID, studentID); err != nil {
		return nil, err
	}
	limit := clamp(f.Limit)
	if limit > 200 {
		limit = 200
	}
	q := `
		SELECT id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		FROM school_attendance
		WHERE tenant_id=$1 AND student_id=$2`
	args := []any{tenantID, studentID}
	n := 3
	if from := strings.TrimSpace(f.From); from != "" {
		if _, _, err := parseRunDate(from); err != nil {
			return nil, apperr.Validation("from must be YYYY-MM-DD", apperr.FieldIssue{Field: "from", Issue: "invalid"})
		}
		q += fmt.Sprintf(` AND recorded_at >= $%d::date`, n)
		args = append(args, from)
		n++
	}
	if to := strings.TrimSpace(f.To); to != "" {
		day, _, err := parseRunDate(to)
		if err != nil {
			return nil, apperr.Validation("to must be YYYY-MM-DD", apperr.FieldIssue{Field: "to", Issue: "invalid"})
		}
		end := day.AddDate(0, 0, 1)
		q += fmt.Sprintf(` AND recorded_at < $%d`, n)
		args = append(args, end)
		n++
	}
	q += fmt.Sprintf(` ORDER BY recorded_at DESC LIMIT $%d`, n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Attendance, 0)
	for rows.Next() {
		a, err := scanAttendance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) PatchParentPreferences(ctx context.Context, tenantID, guardianID string, in school.PatchParentPreferencesInput) (school.ParentPreferences, error) {
	g, err := s.loadGuardian(ctx, tenantID, guardianID)
	if err != nil {
		return school.ParentPreferences{}, err
	}
	if in.NotifyEmail != nil {
		g.NotifyEmail = *in.NotifyEmail
	}
	if in.NotifySMS != nil {
		g.NotifySMS = *in.NotifySMS
	}
	if in.NotifyPush != nil {
		g.NotifyPush = *in.NotifyPush
	}
	if in.NotifyBoarded != nil {
		g.NotifyBoarded = *in.NotifyBoarded
	}
	if in.NotifyArrival != nil {
		g.NotifyArrival = *in.NotifyArrival
	}
	if in.NotifyMissed != nil {
		g.NotifyMissed = *in.NotifyMissed
	}
	if in.QuietHoursStart != nil {
		v := strings.TrimSpace(*in.QuietHoursStart)
		if v != "" && !validHHMM(v) {
			return school.ParentPreferences{}, apperr.Validation("quietHoursStart must be HH:MM", apperr.FieldIssue{Field: "quietHoursStart", Issue: "invalid"})
		}
		g.QuietHoursStart = v
	}
	if in.QuietHoursEnd != nil {
		v := strings.TrimSpace(*in.QuietHoursEnd)
		if v != "" && !validHHMM(v) {
			return school.ParentPreferences{}, apperr.Validation("quietHoursEnd must be HH:MM", apperr.FieldIssue{Field: "quietHoursEnd", Issue: "invalid"})
		}
		g.QuietHoursEnd = v
	}
	g.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_guardians SET notify_email=$1, notify_sms=$2, notify_push=$3,
			notify_boarded=$4, notify_arrival=$5, notify_missed=$6,
			quiet_hours_start=$7, quiet_hours_end=$8, updated_at=$9
		WHERE id=$10 AND tenant_id=$11`,
		g.NotifyEmail, g.NotifySMS, g.NotifyPush,
		g.NotifyBoarded, g.NotifyArrival, g.NotifyMissed,
		g.QuietHoursStart, g.QuietHoursEnd, g.UpdatedAt, guardianID, tenantID,
	)
	if err != nil {
		return school.ParentPreferences{}, err
	}
	return school.PreferencesFromGuardian(g), nil
}

func (s *Service) findStudentStop(ctx context.Context, tenantID, studentID string) (*school.Stop, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT st.id, st.tenant_id, st.route_id, st.seq, st.name, st.site_id, st.lat, st.lng,
			st.window_start, st.window_end, st.geofence_id, st.radius_m, st.notes, st.created_at, st.updated_at
		FROM school_stop_passengers sp
		JOIN school_stops st ON st.id = sp.stop_id AND st.tenant_id = sp.tenant_id
		WHERE sp.tenant_id=$1 AND sp.student_id=$2
		ORDER BY st.seq ASC
		LIMIT 1`, tenantID, studentID)
	st, err := scanStop(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *Service) findRunForStudentDate(ctx context.Context, tenantID, studentID, dateStr, routeID string) (*school.Run, error) {
	q := `
		SELECT r.id, r.tenant_id, r.assignment_id, r.route_id, r.vehicle_id, r.driver_id, r.run_date::text, r.status,
			r.started_at, r.completed_at, r.notes, r.sos_alert_id, r.created_at, r.updated_at
		FROM school_runs r
		WHERE r.tenant_id=$1 AND r.run_date=$2::date AND r.status <> $3`
	args := []any{tenantID, dateStr, school.RunCancelled}
	n := 4
	if routeID != "" {
		q += fmt.Sprintf(` AND r.route_id=$%d`, n)
		args = append(args, routeID)
	} else {
		q += fmt.Sprintf(` AND EXISTS (
			SELECT 1 FROM school_run_stops rs
			JOIN school_stop_passengers sp ON sp.stop_id = rs.stop_id AND sp.tenant_id = rs.tenant_id
			WHERE rs.run_id = r.id AND rs.tenant_id = r.tenant_id AND sp.student_id = $%d
		)`, n)
		args = append(args, studentID)
	}
	q += ` ORDER BY CASE r.status WHEN 'in_progress' THEN 0 WHEN 'scheduled' THEN 1 WHEN 'completed' THEN 2 ELSE 3 END, r.created_at ASC LIMIT 1`

	row := s.Pool.QueryRow(ctx, q, args...)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *Service) latestAttendanceSnap(ctx context.Context, tenantID, runID, studentID string) school.ParentAttendanceSnap {
	snap := school.ParentAttendanceSnap{Status: "waiting"}
	row := s.Pool.QueryRow(ctx, `
		SELECT action, recorded_at FROM school_attendance
		WHERE tenant_id=$1 AND run_id=$2 AND student_id=$3
		ORDER BY recorded_at DESC LIMIT 1`, tenantID, runID, studentID)
	var action string
	var at time.Time
	if err := row.Scan(&action, &at); err != nil {
		return snap
	}
	snap.Action = action
	snap.RecordedAt = &at
	switch action {
	case school.AttendanceBoard:
		snap.Status = "boarded"
		snap.BoardedAt = &at
	case school.AttendanceAlight:
		snap.Status = "alighted"
	case school.AttendanceAbsent:
		snap.Status = "absent"
	case school.AttendanceNoShow:
		snap.Status = "no_show"
	default:
		snap.Status = action
	}
	return snap
}

func validHHMM(v string) bool {
	if len(v) != 5 || v[2] != ':' {
		return false
	}
	h := int(v[0]-'0')*10 + int(v[1]-'0')
	m := int(v[3]-'0')*10 + int(v[4]-'0')
	return h >= 0 && h <= 23 && m >= 0 && m <= 59 &&
		v[0] >= '0' && v[0] <= '9' && v[1] >= '0' && v[1] <= '9' &&
		v[3] >= '0' && v[3] <= '9' && v[4] >= '0' && v[4] <= '9'
}

