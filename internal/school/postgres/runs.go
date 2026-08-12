package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/school"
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
		Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: "school", Payload: payload,
	})
}

func (s *Service) MaterializeRuns(ctx context.Context, tenantID string, in school.MaterializeRunsInput) ([]school.Run, error) {
	day, dateStr, err := parseRunDate(in.Date)
	if err != nil {
		return nil, err
	}
	q := `
		SELECT id, tenant_id, route_id, vehicle_id, driver_id, status, effective_from, effective_to, notes, created_at, updated_at
		FROM school_route_assignments
		WHERE tenant_id=$1 AND status=$2
		  AND (effective_from IS NULL OR effective_from <= $3::date)
		  AND (effective_to IS NULL OR effective_to >= $3::date)`
	args := []any{tenantID, school.AssignmentActive, day}
	n := 4
	if aid := strings.TrimSpace(in.AssignmentID); aid != "" {
		q += fmt.Sprintf(` AND id=$%d`, n)
		args = append(args, aid)
		n++
	}
	if rid := strings.TrimSpace(in.RouteID); rid != "" {
		q += fmt.Sprintf(` AND route_id=$%d`, n)
		args = append(args, rid)
	}
	q += ` ORDER BY created_at ASC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	assignments := make([]school.Assignment, 0)
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(assignments) == 0 {
		return []school.Run{}, nil
	}

	out := make([]school.Run, 0, len(assignments))
	for _, a := range assignments {
		ex, err := s.exceptionForAssignment(ctx, tenantID, a.RouteID, dateStr)
		if err != nil {
			return nil, err
		}
		if ex != nil && ex.Kind == school.ExceptionNoService {
			continue
		}
		assign := a
		if ex != nil && ex.Kind == school.ExceptionAltRoute && ex.AltRouteID != "" {
			assign.RouteID = ex.AltRouteID
		}
		run, created, err := s.ensureRunForAssignment(ctx, tenantID, assign, day, dateStr)
		if err != nil {
			return nil, err
		}
		_ = created
		out = append(out, run)
	}
	return out, nil
}

func (s *Service) ensureRunForAssignment(ctx context.Context, tenantID string, a school.Assignment, day time.Time, dateStr string) (school.Run, bool, error) {
	existing, err := s.loadRunByAssignmentDate(ctx, tenantID, a.ID, dateStr)
	if err == nil {
		return existing, false, nil
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeNotFound {
		return school.Run{}, false, err
	}

	stops, err := s.ListStops(ctx, tenantID, a.RouteID)
	if err != nil {
		return school.Run{}, false, err
	}
	now := time.Now().UTC()
	run := school.Run{
		ID: ids.New("srn"), TenantID: tenantID, AssignmentID: a.ID, RouteID: a.RouteID,
		VehicleID: a.VehicleID, DriverID: a.DriverID, RunDate: dateStr, Status: school.RunScheduled,
		CreatedAt: now, UpdatedAt: now,
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return school.Run{}, false, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO school_runs (
			id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date, status,
			notes, sos_alert_id, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7::date,$8,'','',$9,$9)
		ON CONFLICT (assignment_id, run_date) DO NOTHING`,
		run.ID, tenantID, a.ID, a.RouteID, a.VehicleID, a.DriverID, day, school.RunScheduled, now,
	)
	if err != nil {
		return school.Run{}, false, err
	}

	var insertedID string
	err = tx.QueryRow(ctx, `
		SELECT id FROM school_runs WHERE tenant_id=$1 AND assignment_id=$2 AND run_date=$3::date`,
		tenantID, a.ID, day).Scan(&insertedID)
	if err != nil {
		return school.Run{}, false, err
	}
	created := insertedID == run.ID
	if !created {
		if err := tx.Commit(ctx); err != nil {
			return school.Run{}, false, err
		}
		loaded, lerr := s.loadRun(ctx, tenantID, insertedID)
		return loaded, false, lerr
	}

	for _, st := range stops {
		_, err = tx.Exec(ctx, `
			INSERT INTO school_run_stops (run_id, stop_id, tenant_id, seq, status)
			VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (run_id, stop_id) DO NOTHING`,
			run.ID, st.ID, tenantID, st.Seq, school.StopPending,
		)
		if err != nil {
			return school.Run{}, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return school.Run{}, false, err
	}
	return run, true, nil
}

func (s *Service) ListRuns(ctx context.Context, tenantID string, f school.RunListFilter) ([]school.Run, error) {
	_, dateStr, err := parseRunDate(f.Date)
	if err != nil {
		return nil, err
	}
	limit := clamp(f.Limit)
	q := `
		SELECT id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date::text, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		FROM school_runs WHERE tenant_id=$1 AND run_date=$2::date`
	args := []any{tenantID, dateStr}
	n := 3
	if st := strings.TrimSpace(f.Status); st != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, st)
		n++
	}
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND route_id=$%d`, n)
		args = append(args, rid)
		n++
	}
	if did := strings.TrimSpace(f.DriverID); did != "" {
		q += fmt.Sprintf(` AND driver_id=$%d`, n)
		args = append(args, did)
		n++
	}
	if vid := strings.TrimSpace(f.VehicleID); vid != "" {
		q += fmt.Sprintf(` AND vehicle_id=$%d`, n)
		args = append(args, vid)
		n++
	}
	q += fmt.Sprintf(` ORDER BY created_at ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.Run, 0)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) GetRun(ctx context.Context, tenantID, id string) (school.Run, error) {
	return s.loadRun(ctx, tenantID, id)
}

func (s *Service) PatchRun(ctx context.Context, tenantID, id string, in school.PatchRunInput) (school.Run, error) {
	run, err := s.loadRun(ctx, tenantID, id)
	if err != nil {
		return school.Run{}, err
	}
	now := time.Now().UTC()
	if in.Status != nil {
		st := school.NormalizeRunStatus(*in.Status)
		if st == "" {
			return school.Run{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
		}
		if err := validateAdminRunTransition(run.Status, st); err != nil {
			return school.Run{}, err
		}
		run.Status = st
		switch st {
		case school.RunInProgress:
			if run.StartedAt == nil {
				run.StartedAt = &now
			}
		case school.RunCompleted:
			if run.StartedAt == nil {
				run.StartedAt = &now
			}
			run.CompletedAt = &now
		case school.RunCancelled:
			// leave timestamps
		}
	}
	if in.Notes != nil {
		run.Notes = strings.TrimSpace(*in.Notes)
	}
	run.UpdatedAt = now
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_runs SET status=$1, started_at=$2, completed_at=$3, notes=$4, updated_at=$5
		WHERE id=$6 AND tenant_id=$7`,
		run.Status, run.StartedAt, run.CompletedAt, run.Notes, now, id, tenantID,
	)
	if err != nil {
		return school.Run{}, err
	}
	if in.Status != nil {
		switch run.Status {
		case school.RunInProgress:
			s.publish(ctx, eventbus.TypeSchoolRunStarted, tenantID, "school.run_started:"+id, map[string]any{
				"runId": id, "vehicleId": run.VehicleID, "driverId": run.DriverID,
			})
		case school.RunCompleted:
			s.publish(ctx, eventbus.TypeSchoolRunCompleted, tenantID, "school.run_completed:"+id, map[string]any{
				"runId": id, "vehicleId": run.VehicleID,
			})
		}
	}
	return run, nil
}

func validateAdminRunTransition(from, to string) error {
	if from == to {
		return nil
	}
	switch from {
	case school.RunScheduled:
		if to == school.RunInProgress || to == school.RunCancelled {
			return nil
		}
	case school.RunInProgress:
		if to == school.RunCompleted || to == school.RunCancelled {
			return nil
		}
	case school.RunCompleted, school.RunCancelled:
		return apperr.Conflict(fmt.Sprintf("cannot change status from %s", from))
	}
	return apperr.Conflict(fmt.Sprintf("cannot transition run from %s to %s", from, to))
}

func (s *Service) resolvePositionSource(ctx context.Context, tenantID, vehicleID string) (string, school.TenantSettings, error) {
	settings, err := s.GetSettings(ctx, tenantID)
	if err != nil {
		return "", settings, err
	}
	override := ""
	if vehicleID != "" && s.Vehicles != nil {
		if v, verr := s.Vehicles.Get(ctx, tenantID, vehicleID); verr == nil {
			override = v.SchoolPositionSource
		}
	}
	return school.EffectivePositionSource(settings.PositionSource, override), settings, nil
}

func (s *Service) DriverMe(ctx context.Context, tenantID, driverID string) (school.DriverProfile, error) {
	if strings.TrimSpace(driverID) == "" {
		return school.DriverProfile{}, apperr.Forbidden("driver profile required")
	}
	vehicleID := ""
	rows, err := s.Pool.Query(ctx, `
		SELECT vehicle_id FROM school_route_assignments
		WHERE tenant_id=$1 AND driver_id=$2 AND status=$3
		ORDER BY updated_at DESC LIMIT 1`, tenantID, driverID, school.AssignmentActive)
	if err != nil {
		return school.DriverProfile{}, err
	}
	defer rows.Close()
	if rows.Next() {
		_ = rows.Scan(&vehicleID)
	}
	src, settings, err := s.resolvePositionSource(ctx, tenantID, vehicleID)
	if err != nil {
		return school.DriverProfile{}, err
	}
	phoneOK := school.PhoneTrackingAllowed(src)
	return school.DriverProfile{
		DriverID:               driverID,
		VehicleID:              vehicleID,
		PositionSource:         src,
		PhoneTrackingEligible:  phoneOK,
		ShareMedicalWithDriver: settings.ShareMedicalWithDriver,
	}, nil
}

func (s *Service) ListDriverRunsToday(ctx context.Context, tenantID, driverID, date string) ([]school.Run, error) {
	if strings.TrimSpace(driverID) == "" {
		return nil, apperr.Forbidden("driver profile required")
	}
	return s.ListRuns(ctx, tenantID, school.RunListFilter{Date: date, DriverID: driverID})
}

func (s *Service) GetRunBoard(ctx context.Context, tenantID, runID string) (school.RunBoard, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return school.RunBoard{}, err
	}
	posSrc, settings, err := s.resolvePositionSource(ctx, tenantID, run.VehicleID)
	if err != nil {
		return school.RunBoard{}, err
	}
	route, err := s.loadRoute(ctx, tenantID, run.RouteID)
	if err != nil {
		return school.RunBoard{}, err
	}
	vehicleLabel := run.VehicleID
	if s.Vehicles != nil && run.VehicleID != "" {
		if v, verr := s.Vehicles.Get(ctx, tenantID, run.VehicleID); verr == nil {
			vehicleLabel = v.Plate
			if vehicleLabel == "" {
				vehicleLabel = v.ID
			}
		}
	}

	rsRows, err := s.Pool.Query(ctx, `
		SELECT rs.run_id, rs.stop_id, rs.tenant_id, rs.seq, rs.status, rs.arrived_at, rs.departed_at,
			st.name, st.lat, st.lng, st.radius_m, st.window_start, st.window_end
		FROM school_run_stops rs
		JOIN school_stops st ON st.id = rs.stop_id AND st.tenant_id = rs.tenant_id
		WHERE rs.tenant_id=$1 AND rs.run_id=$2
		ORDER BY rs.seq ASC`, tenantID, runID)
	if err != nil {
		return school.RunBoard{}, err
	}
	defer rsRows.Close()

	type stopRow struct {
		rs   school.RunStop
		name string
		lat  *float64
		lng  *float64
		rad  int
		ws   string
		we   string
	}
	stopRows := make([]stopRow, 0)
	for rsRows.Next() {
		var sr stopRow
		if err := rsRows.Scan(&sr.rs.RunID, &sr.rs.StopID, &sr.rs.TenantID, &sr.rs.Seq, &sr.rs.Status,
			&sr.rs.ArrivedAt, &sr.rs.DepartedAt, &sr.name, &sr.lat, &sr.lng, &sr.rad, &sr.ws, &sr.we); err != nil {
			return school.RunBoard{}, err
		}
		stopRows = append(stopRows, sr)
	}
	if err := rsRows.Err(); err != nil {
		return school.RunBoard{}, err
	}

	// Latest attendance per student+stop for this run.
	attRows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT ON (student_id, stop_id)
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		FROM school_attendance
		WHERE tenant_id=$1 AND run_id=$2
		ORDER BY student_id, stop_id, recorded_at DESC`, tenantID, runID)
	if err != nil {
		return school.RunBoard{}, err
	}
	defer attRows.Close()
	attByStopStudent := map[string]school.Attendance{}
	for attRows.Next() {
		a, err := scanAttendance(attRows)
		if err != nil {
			return school.RunBoard{}, err
		}
		attByStopStudent[a.StopID+"|"+a.StudentID] = a
	}
	if err := attRows.Err(); err != nil {
		return school.RunBoard{}, err
	}

	boardStops := make([]school.BoardStop, 0, len(stopRows))
	for _, sr := range stopRows {
		pids, err := s.ListStopPassengers(ctx, tenantID, sr.rs.StopID)
		if err != nil {
			return school.RunBoard{}, err
		}
		students := make([]school.BoardStudent, 0, len(pids))
		for _, pid := range pids {
			st, err := s.loadStudent(ctx, tenantID, pid)
			if err != nil {
				continue
			}
			bs := school.BoardStudent{
				ID: st.ID, DisplayName: displayName(st), PhotoURL: nil,
			}
			if settings.ShareMedicalWithDriver {
				bs.MedicalNotes = st.MedicalNotes
			}
			if att, ok := attByStopStudent[sr.rs.StopID+"|"+pid]; ok {
				cp := att
				bs.Attendance = &cp
			}
			students = append(students, bs)
		}
		boardStops = append(boardStops, school.BoardStop{
			ID: sr.rs.StopID, Seq: sr.rs.Seq, Name: sr.name, Lat: sr.lat, Lng: sr.lng,
			RadiusM: sr.rad, WindowStart: sr.ws, WindowEnd: sr.we, Status: sr.rs.Status,
			ArrivedAt: sr.rs.ArrivedAt, DepartedAt: sr.rs.DepartedAt, Students: students,
		})
	}

	return school.RunBoard{
		RunID: run.ID, Status: run.Status, RunDate: run.RunDate,
		Route:          school.RouteBrief{ID: route.ID, Name: route.Name, Code: route.Code},
		Vehicle:        school.VehicleBrief{ID: run.VehicleID, Label: vehicleLabel},
		PositionSource: posSrc,
		Stops:          boardStops,
	}, nil
}

func displayName(st school.Student) string {
	fn := strings.TrimSpace(st.FirstName)
	ln := strings.TrimSpace(st.LastName)
	if fn == "" {
		return ln
	}
	if ln == "" {
		return fn
	}
	initial := string([]rune(ln)[0])
	return fn + " " + initial + "."
}

func (s *Service) assertDriverOwnsRun(run school.Run, actorDriverID string) error {
	if strings.TrimSpace(actorDriverID) == "" {
		return apperr.Forbidden("driver profile required")
	}
	if run.DriverID != "" && run.DriverID != actorDriverID {
		return apperr.Forbidden("run not assigned to this driver")
	}
	return nil
}

func (s *Service) StartRun(ctx context.Context, tenantID, runID, actorDriverID string) (school.Run, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return school.Run{}, err
	}
	if err := s.assertDriverOwnsRun(run, actorDriverID); err != nil {
		return school.Run{}, err
	}
	if run.Status == school.RunInProgress {
		return run, nil
	}
	if run.Status != school.RunScheduled {
		return school.Run{}, apperr.Conflict(fmt.Sprintf("cannot start run in status %s", run.Status))
	}
	now := time.Now().UTC()
	run.Status = school.RunInProgress
	run.StartedAt = &now
	run.UpdatedAt = now
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_runs SET status=$1, started_at=$2, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		run.Status, now, runID, tenantID)
	if err != nil {
		return school.Run{}, err
	}
	s.publish(ctx, eventbus.TypeSchoolRunStarted, tenantID, "school.run_started:"+runID, map[string]any{
		"runId": runID, "vehicleId": run.VehicleID, "driverId": run.DriverID,
	})
	return run, nil
}

func (s *Service) CompleteRun(ctx context.Context, tenantID, runID, actorDriverID string) (school.Run, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return school.Run{}, err
	}
	if err := s.assertDriverOwnsRun(run, actorDriverID); err != nil {
		return school.Run{}, err
	}
	if run.Status == school.RunCompleted {
		return run, nil
	}
	if run.Status != school.RunInProgress {
		return school.Run{}, apperr.Conflict(fmt.Sprintf("cannot complete run in status %s", run.Status))
	}
	now := time.Now().UTC()
	run.Status = school.RunCompleted
	run.CompletedAt = &now
	run.UpdatedAt = now
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_runs SET status=$1, completed_at=$2, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
		run.Status, now, runID, tenantID)
	if err != nil {
		return school.Run{}, err
	}
	s.publish(ctx, eventbus.TypeSchoolRunCompleted, tenantID, "school.run_completed:"+runID, map[string]any{
		"runId": runID, "vehicleId": run.VehicleID,
	})
	return run, nil
}

func (s *Service) ArriveStop(ctx context.Context, tenantID, runID, stopID, actorDriverID string) (school.RunStop, error) {
	return s.touchStop(ctx, tenantID, runID, stopID, actorDriverID, true)
}

func (s *Service) DepartStop(ctx context.Context, tenantID, runID, stopID, actorDriverID string) (school.RunStop, error) {
	return s.touchStop(ctx, tenantID, runID, stopID, actorDriverID, false)
}

func (s *Service) touchStop(ctx context.Context, tenantID, runID, stopID, actorDriverID string, arrive bool) (school.RunStop, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return school.RunStop{}, err
	}
	if err := s.assertDriverOwnsRun(run, actorDriverID); err != nil {
		return school.RunStop{}, err
	}
	if run.Status != school.RunInProgress {
		return school.RunStop{}, apperr.Conflict("run must be in_progress")
	}
	rs, err := s.loadRunStop(ctx, tenantID, runID, stopID)
	if err != nil {
		return school.RunStop{}, err
	}
	now := time.Now().UTC()
	if arrive {
		if rs.Status == school.StopArrived || rs.Status == school.StopDeparted {
			return rs, nil
		}
		rs.Status = school.StopArrived
		rs.ArrivedAt = &now
		_, err = s.Pool.Exec(ctx, `
			UPDATE school_run_stops SET status=$1, arrived_at=$2 WHERE run_id=$3 AND stop_id=$4 AND tenant_id=$5`,
			rs.Status, now, runID, stopID, tenantID)
		if err != nil {
			return school.RunStop{}, err
		}
		s.publish(ctx, eventbus.TypeSchoolStopArrived, tenantID, "school.stop_arrived:"+runID+":"+stopID, map[string]any{
			"runId": runID, "stopId": stopID, "vehicleId": run.VehicleID,
		})
		return rs, nil
	}
	if rs.Status == school.StopDeparted {
		return rs, nil
	}
	if rs.Status != school.StopArrived {
		return school.RunStop{}, apperr.Conflict("must arrive before depart")
	}
	rs.Status = school.StopDeparted
	rs.DepartedAt = &now
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_run_stops SET status=$1, departed_at=$2 WHERE run_id=$3 AND stop_id=$4 AND tenant_id=$5`,
		rs.Status, now, runID, stopID, tenantID)
	if err != nil {
		return school.RunStop{}, err
	}
	s.publish(ctx, eventbus.TypeSchoolStopDeparted, tenantID, "school.stop_departed:"+runID+":"+stopID, map[string]any{
		"runId": runID, "stopId": stopID, "vehicleId": run.VehicleID,
	})
	return rs, nil
}

func (s *Service) RecordAttendance(ctx context.Context, tenantID, runID, actorDriverID string, in school.AttendanceInput) (school.Attendance, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return school.Attendance{}, err
	}
	if err := s.assertDriverOwnsRun(run, actorDriverID); err != nil {
		return school.Attendance{}, err
	}
	if run.Status != school.RunInProgress && run.Status != school.RunCompleted {
		return school.Attendance{}, apperr.Conflict("run must be in_progress or completed")
	}
	action := school.NormalizeAttendanceAction(in.Action)
	if action == "" {
		return school.Attendance{}, apperr.Validation("invalid action", apperr.FieldIssue{Field: "action", Issue: "invalid"})
	}
	studentID := strings.TrimSpace(in.StudentID)
	stopID := strings.TrimSpace(in.StopID)
	if studentID == "" {
		return school.Attendance{}, apperr.Validation("studentId required", apperr.FieldIssue{Field: "studentId", Issue: "required"})
	}
	if stopID == "" {
		return school.Attendance{}, apperr.Validation("stopId required", apperr.FieldIssue{Field: "stopId", Issue: "required"})
	}
	if _, err := s.loadStudent(ctx, tenantID, studentID); err != nil {
		return school.Attendance{}, err
	}
	if _, err := s.loadRunStop(ctx, tenantID, runID, stopID); err != nil {
		return school.Attendance{}, err
	}
	idem := strings.TrimSpace(in.IdempotencyKey)
	if idem != "" {
		if existing, eerr := s.loadAttendanceByIdem(ctx, tenantID, idem); eerr == nil {
			return existing, nil
		}
	}
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = school.AttendanceSourceDriver
	}
	recordedAt := time.Now().UTC()
	if in.At != nil {
		recordedAt = in.At.UTC()
	}
	now := time.Now().UTC()
	att := school.Attendance{
		ID: ids.New("sat"), TenantID: tenantID, RunID: runID, StudentID: studentID, StopID: stopID,
		Action: action, Source: source, Note: strings.TrimSpace(in.Note),
		RecordedAt: recordedAt, IdempotencyKey: idem, CreatedAt: now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO school_attendance (
			id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		att.ID, tenantID, runID, studentID, stopID, action, source, att.Note, recordedAt, idem, now,
	)
	if err != nil {
		if idem != "" {
			if existing, eerr := s.loadAttendanceByIdem(ctx, tenantID, idem); eerr == nil {
				return existing, nil
			}
		}
		return school.Attendance{}, err
	}
	switch action {
	case school.AttendanceBoard:
		s.publish(ctx, eventbus.TypeSchoolStudentBoarded, tenantID, "school.student_boarded:"+att.ID, map[string]any{
			"runId": runID, "studentId": studentID, "stopId": stopID, "attendanceId": att.ID,
		})
	case school.AttendanceAlight:
		s.publish(ctx, eventbus.TypeSchoolStudentAlighted, tenantID, "school.student_alighted:"+att.ID, map[string]any{
			"runId": runID, "studentId": studentID, "stopId": stopID, "attendanceId": att.ID,
		})
	}
	return att, nil
}

func (s *Service) RecordAttendanceBatch(ctx context.Context, tenantID, runID, actorDriverID string, in school.AttendanceBatchInput) ([]school.Attendance, error) {
	out := make([]school.Attendance, 0, len(in.Items))
	for _, item := range in.Items {
		att, err := s.RecordAttendance(ctx, tenantID, runID, actorDriverID, item)
		if err != nil {
			return nil, err
		}
		out = append(out, att)
	}
	return out, nil
}

func (s *Service) RaiseSOS(ctx context.Context, tenantID, runID, actorDriverID string, in school.SOSInput) (school.Run, error) {
	run, err := s.loadRun(ctx, tenantID, runID)
	if err != nil {
		return school.Run{}, err
	}
	if err := s.assertDriverOwnsRun(run, actorDriverID); err != nil {
		return school.Run{}, err
	}
	now := time.Now().UTC()
	alertID := ""
	if s.Alerts != nil {
		al, aerr := s.Alerts.Create(ctx, alerts.Alert{
			TenantID:  tenantID,
			Severity:  alerts.SeverityCritical,
			Type:      "school_sos",
			VehicleID: run.VehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: now,
			Notes:     strings.TrimSpace(in.Note),
			Lat:       in.Lat,
			Lng:       in.Lng,
		})
		if aerr == nil {
			alertID = al.ID
			s.publish(ctx, eventbus.TypeAlertCreated, tenantID, "school_sos:"+runID+":"+al.ID, map[string]any{
				"alertId": al.ID, "type": "school_sos", "vehicleId": run.VehicleID,
				"runId": runID, "driverId": run.DriverID,
			})
		}
	}
	if alertID != "" {
		run.SOSAlertID = alertID
		run.UpdatedAt = now
		_, _ = s.Pool.Exec(ctx, `
			UPDATE school_runs SET sos_alert_id=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
			alertID, now, runID, tenantID)
	}
	note := strings.TrimSpace(in.Note)
	if note != "" && run.Notes == "" {
		run.Notes = note
	}
	s.publish(ctx, eventbus.TypeSchoolSOS, tenantID, "school.sos:"+runID+":"+now.Format(time.RFC3339Nano), map[string]any{
		"runId": runID, "vehicleId": run.VehicleID, "driverId": run.DriverID, "alertId": alertID, "note": note,
	})
	return run, nil
}

func scanRun(row scannable) (school.Run, error) {
	var r school.Run
	err := row.Scan(&r.ID, &r.TenantID, &r.AssignmentID, &r.RouteID, &r.VehicleID, &r.DriverID, &r.RunDate,
		&r.Status, &r.StartedAt, &r.CompletedAt, &r.Notes, &r.SOSAlertID, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

func scanAttendance(row scannable) (school.Attendance, error) {
	var a school.Attendance
	err := row.Scan(&a.ID, &a.TenantID, &a.RunID, &a.StudentID, &a.StopID, &a.Action, &a.Source,
		&a.Note, &a.RecordedAt, &a.IdempotencyKey, &a.CreatedAt)
	return a, err
}

func (s *Service) loadRun(ctx context.Context, tenantID, id string) (school.Run, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date::text, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		FROM school_runs WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	r, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Run{}, apperr.NotFound("school run")
	}
	return r, err
}

func (s *Service) loadRunByAssignmentDate(ctx context.Context, tenantID, assignmentID, dateStr string) (school.Run, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, assignment_id, route_id, vehicle_id, driver_id, run_date::text, status,
			started_at, completed_at, notes, sos_alert_id, created_at, updated_at
		FROM school_runs WHERE tenant_id=$1 AND assignment_id=$2 AND run_date=$3::date`, tenantID, assignmentID, dateStr)
	r, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Run{}, apperr.NotFound("school run")
	}
	return r, err
}

func (s *Service) loadRunStop(ctx context.Context, tenantID, runID, stopID string) (school.RunStop, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT run_id, stop_id, tenant_id, seq, status, arrived_at, departed_at
		FROM school_run_stops WHERE tenant_id=$1 AND run_id=$2 AND stop_id=$3`, tenantID, runID, stopID)
	var rs school.RunStop
	err := row.Scan(&rs.RunID, &rs.StopID, &rs.TenantID, &rs.Seq, &rs.Status, &rs.ArrivedAt, &rs.DepartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.RunStop{}, apperr.NotFound("school run stop")
	}
	return rs, err
}

func (s *Service) loadAttendanceByIdem(ctx context.Context, tenantID, idem string) (school.Attendance, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, run_id, student_id, stop_id, action, source, note, recorded_at, idempotency_key, created_at
		FROM school_attendance WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, idem)
	a, err := scanAttendance(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return school.Attendance{}, apperr.NotFound("school attendance")
	}
	return a, err
}
