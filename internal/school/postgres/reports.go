package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func parseReportDateRange(fromRaw, toRaw string) (from, to time.Time, fromStr, toStr string, err error) {
	fromRaw = strings.TrimSpace(fromRaw)
	toRaw = strings.TrimSpace(toRaw)
	if fromRaw == "" || toRaw == "" {
		return time.Time{}, time.Time{}, "", "", apperr.Validation("from and to are required (YYYY-MM-DD)",
			apperr.FieldIssue{Field: "from", Issue: "required"})
	}
	from, fromStr, err = parseExceptionDate(fromRaw)
	if err != nil {
		return time.Time{}, time.Time{}, "", "", err
	}
	to, toStr, err = parseExceptionDate(toRaw)
	if err != nil {
		return time.Time{}, time.Time{}, "", "", err
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, "", "", apperr.Validation("to must be on or after from",
			apperr.FieldIssue{Field: "to", Issue: "invalid"})
	}
	return from, to, fromStr, toStr, nil
}

func (s *Service) ListAttendanceReport(ctx context.Context, tenantID string, f school.AttendanceReportFilter) ([]school.AttendanceReportRow, error) {
	_, _, fromStr, toStr, err := parseReportDateRange(f.From, f.To)
	if err != nil {
		return nil, err
	}
	limit := clamp(f.Limit)
	args := []any{tenantID, fromStr, toStr}
	q := `
		SELECT st.id, st.first_name, st.last_name, st.grade, st.class_name,
			COUNT(DISTINCT a.run_id) AS run_days,
			COUNT(*) FILTER (WHERE a.action='board') AS boarded,
			COUNT(*) FILTER (WHERE a.action='alight') AS alighted,
			COUNT(*) FILTER (WHERE a.action='absent') AS absent,
			COUNT(*) FILTER (WHERE a.action='no_show') AS no_show
		FROM school_attendance a
		JOIN school_runs r ON r.id=a.run_id AND r.tenant_id=a.tenant_id
		JOIN school_students st ON st.id=a.student_id AND st.tenant_id=a.tenant_id
		WHERE a.tenant_id=$1
			AND r.run_date >= $2::date AND r.run_date <= $3::date`
	n := 4
	if sid := strings.TrimSpace(f.StudentID); sid != "" {
		q += fmt.Sprintf(` AND st.id=$%d`, n)
		args = append(args, sid)
		n++
	}
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND r.route_id=$%d`, n)
		args = append(args, rid)
		n++
	}
	q += `
		GROUP BY st.id, st.first_name, st.last_name, st.grade, st.class_name
		ORDER BY st.last_name ASC, st.first_name ASC`
	q += fmt.Sprintf(` LIMIT $%d`, n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.AttendanceReportRow, 0)
	for rows.Next() {
		var row school.AttendanceReportRow
		var first, last string
		if err := rows.Scan(
			&row.StudentID, &first, &last, &row.Grade, &row.ClassName,
			&row.RunDays, &row.BoardedCount, &row.AlightedCount, &row.AbsentCount, &row.NoShowCount,
		); err != nil {
			return nil, err
		}
		row.StudentName = school.DisplayName(first, last)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) ListOnTimeReport(ctx context.Context, tenantID string, f school.OnTimeReportFilter) ([]school.OnTimeReportRow, error) {
	_, _, fromStr, toStr, err := parseReportDateRange(f.From, f.To)
	if err != nil {
		return nil, err
	}
	limit := clamp(f.Limit)
	args := []any{tenantID, fromStr, toStr}
	q := `
		SELECT r.run_date::text, r.id, r.route_id, rt.name, rs.stop_id, st.name,
			st.window_start, st.window_end, rs.arrived_at, rs.status
		FROM school_run_stops rs
		JOIN school_runs r ON r.id=rs.run_id AND r.tenant_id=rs.tenant_id
		JOIN school_stops st ON st.id=rs.stop_id AND st.tenant_id=rs.tenant_id
		JOIN school_routes rt ON rt.id=r.route_id AND rt.tenant_id=r.tenant_id
		WHERE rs.tenant_id=$1
			AND r.run_date >= $2::date AND r.run_date <= $3::date`
	n := 4
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND r.route_id=$%d`, n)
		args = append(args, rid)
		n++
	}
	q += fmt.Sprintf(` ORDER BY r.run_date ASC, rs.seq ASC LIMIT $%d`, n)
	args = append(args, limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.OnTimeReportRow, 0)
	for rows.Next() {
		var row school.OnTimeReportRow
		var arrived *time.Time
		if err := rows.Scan(
			&row.Date, &row.RunID, &row.RouteID, &row.RouteName, &row.StopID, &row.StopName,
			&row.WindowStart, &row.WindowEnd, &arrived, &row.Status,
		); err != nil {
			return nil, err
		}
		row.ArrivedAt = arrived
		if arrived != nil && strings.TrimSpace(row.WindowEnd) != "" {
			if delay, onTime, ok := delayVsWindow(*arrived, row.Date, row.WindowEnd); ok {
				row.DelayMinutes = &delay
				row.OnTime = &onTime
			}
		} else if arrived != nil && strings.TrimSpace(row.WindowStart) != "" {
			if delay, onTime, ok := delayVsWindow(*arrived, row.Date, row.WindowStart); ok {
				row.DelayMinutes = &delay
				row.OnTime = &onTime
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// delayVsWindow compares arrival to HH:MM window on the run date (UTC).
func delayVsWindow(arrived time.Time, dateStr, windowHHMM string) (delayMin int, onTime bool, ok bool) {
	parts := strings.Split(strings.TrimSpace(windowHHMM), ":")
	if len(parts) < 2 {
		return 0, false, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, false, false
	}
	day, err := time.ParseInLocation("2006-01-02", dateStr, time.UTC)
	if err != nil {
		return 0, false, false
	}
	deadline := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, time.UTC)
	diff := int(arrived.UTC().Sub(deadline).Minutes())
	return diff, diff <= 0, true
}
