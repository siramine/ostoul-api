package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func parseExceptionDate(raw string) (time.Time, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, "", apperr.Validation("date required", apperr.FieldIssue{Field: "date", Issue: "required"})
	}
	day, err := time.ParseInLocation("2006-01-02", raw, time.UTC)
	if err != nil {
		return time.Time{}, "", apperr.Validation("date must be YYYY-MM-DD", apperr.FieldIssue{Field: "date", Issue: "invalid"})
	}
	return day, day.Format("2006-01-02"), nil
}

func (s *Service) CreateCalendarException(ctx context.Context, tenantID string, in school.CreateCalendarExceptionInput) (school.CalendarException, error) {
	day, dateStr, err := parseExceptionDate(in.Date)
	if err != nil {
		return school.CalendarException{}, err
	}
	kind := school.NormalizeExceptionKind(in.Kind)
	if kind == "" {
		return school.CalendarException{}, apperr.Validation("kind must be no_service or alt_route", apperr.FieldIssue{Field: "kind", Issue: "invalid"})
	}
	routeID := strings.TrimSpace(in.RouteID)
	altRouteID := strings.TrimSpace(in.AltRouteID)
	if kind == school.ExceptionAltRoute {
		if routeID == "" {
			return school.CalendarException{}, apperr.Validation("routeId required for alt_route", apperr.FieldIssue{Field: "routeId", Issue: "required"})
		}
		if altRouteID == "" {
			return school.CalendarException{}, apperr.Validation("altRouteId required for alt_route", apperr.FieldIssue{Field: "altRouteId", Issue: "required"})
		}
		if altRouteID == routeID {
			return school.CalendarException{}, apperr.Validation("altRouteId must differ from routeId", apperr.FieldIssue{Field: "altRouteId", Issue: "invalid"})
		}
	} else {
		altRouteID = ""
	}
	if routeID != "" {
		if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
			return school.CalendarException{}, err
		}
	}
	if altRouteID != "" {
		if _, err := s.loadRoute(ctx, tenantID, altRouteID); err != nil {
			return school.CalendarException{}, err
		}
	}
	now := time.Now().UTC()
	ex := school.CalendarException{
		ID: ids.New("sce"), TenantID: tenantID, Date: dateStr, Kind: kind,
		RouteID: routeID, AltRouteID: altRouteID,
		Name: strings.TrimSpace(in.Name), Notes: strings.TrimSpace(in.Notes),
		CreatedAt: now, UpdatedAt: now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO school_calendar_exceptions (
			id, tenant_id, exception_date, kind, route_id, alt_route_id, name, notes, created_at, updated_at
		) VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,$9,$9)`,
		ex.ID, tenantID, day, ex.Kind, ex.RouteID, ex.AltRouteID, ex.Name, ex.Notes, now)
	if err != nil {
		if strings.Contains(err.Error(), "school_calendar_exceptions_tenant_date_route_uidx") ||
			strings.Contains(err.Error(), "unique") {
			return school.CalendarException{}, apperr.Conflict("calendar exception already exists for date/route")
		}
		return school.CalendarException{}, err
	}
	return ex, nil
}

func (s *Service) GetCalendarException(ctx context.Context, tenantID, id string) (school.CalendarException, error) {
	return s.loadCalendarException(ctx, tenantID, id)
}

func (s *Service) ListCalendarExceptions(ctx context.Context, tenantID string, f school.CalendarExceptionListFilter) ([]school.CalendarException, error) {
	limit := clamp(f.Limit)
	q := `
		SELECT id, tenant_id, exception_date::text, kind, route_id, alt_route_id, name, notes, created_at, updated_at
		FROM school_calendar_exceptions
		WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if from := strings.TrimSpace(f.From); from != "" {
		if _, _, err := parseExceptionDate(from); err != nil {
			return nil, err
		}
		q += fmt.Sprintf(` AND exception_date >= $%d::date`, n)
		args = append(args, from)
		n++
	}
	if to := strings.TrimSpace(f.To); to != "" {
		if _, _, err := parseExceptionDate(to); err != nil {
			return nil, err
		}
		q += fmt.Sprintf(` AND exception_date <= $%d::date`, n)
		args = append(args, to)
		n++
	}
	if rid := strings.TrimSpace(f.RouteID); rid != "" {
		q += fmt.Sprintf(` AND (route_id=$%d OR route_id='')`, n)
		args = append(args, rid)
		n++
	}
	if kind := school.NormalizeExceptionKind(f.Kind); kind != "" {
		q += fmt.Sprintf(` AND kind=$%d`, n)
		args = append(args, kind)
		n++
	}
	q += fmt.Sprintf(` ORDER BY exception_date DESC, created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]school.CalendarException, 0)
	for rows.Next() {
		ex, err := scanCalendarException(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ex)
	}
	return out, rows.Err()
}

func (s *Service) PatchCalendarException(ctx context.Context, tenantID, id string, in school.PatchCalendarExceptionInput) (school.CalendarException, error) {
	ex, err := s.loadCalendarException(ctx, tenantID, id)
	if err != nil {
		return school.CalendarException{}, err
	}
	day, err := time.ParseInLocation("2006-01-02", ex.Date, time.UTC)
	if err != nil {
		return school.CalendarException{}, apperr.Internal("exception date", err)
	}
	if in.Date != nil {
		day, ex.Date, err = parseExceptionDate(*in.Date)
		if err != nil {
			return school.CalendarException{}, err
		}
	}
	if in.Kind != nil {
		kind := school.NormalizeExceptionKind(*in.Kind)
		if kind == "" {
			return school.CalendarException{}, apperr.Validation("kind must be no_service or alt_route", apperr.FieldIssue{Field: "kind", Issue: "invalid"})
		}
		ex.Kind = kind
	}
	if in.RouteID != nil {
		ex.RouteID = strings.TrimSpace(*in.RouteID)
	}
	if in.AltRouteID != nil {
		ex.AltRouteID = strings.TrimSpace(*in.AltRouteID)
	}
	if in.Name != nil {
		ex.Name = strings.TrimSpace(*in.Name)
	}
	if in.Notes != nil {
		ex.Notes = strings.TrimSpace(*in.Notes)
	}
	if ex.Kind == school.ExceptionAltRoute {
		if ex.RouteID == "" {
			return school.CalendarException{}, apperr.Validation("routeId required for alt_route", apperr.FieldIssue{Field: "routeId", Issue: "required"})
		}
		if ex.AltRouteID == "" {
			return school.CalendarException{}, apperr.Validation("altRouteId required for alt_route", apperr.FieldIssue{Field: "altRouteId", Issue: "required"})
		}
		if ex.AltRouteID == ex.RouteID {
			return school.CalendarException{}, apperr.Validation("altRouteId must differ from routeId", apperr.FieldIssue{Field: "altRouteId", Issue: "invalid"})
		}
	} else {
		ex.AltRouteID = ""
	}
	if ex.RouteID != "" {
		if _, err := s.loadRoute(ctx, tenantID, ex.RouteID); err != nil {
			return school.CalendarException{}, err
		}
	}
	if ex.AltRouteID != "" {
		if _, err := s.loadRoute(ctx, tenantID, ex.AltRouteID); err != nil {
			return school.CalendarException{}, err
		}
	}
	ex.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE school_calendar_exceptions SET
			exception_date=$3::date, kind=$4, route_id=$5, alt_route_id=$6, name=$7, notes=$8, updated_at=$9
		WHERE id=$1 AND tenant_id=$2`,
		ex.ID, tenantID, day, ex.Kind, ex.RouteID, ex.AltRouteID, ex.Name, ex.Notes, ex.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "unique") {
			return school.CalendarException{}, apperr.Conflict("calendar exception already exists for date/route")
		}
		return school.CalendarException{}, err
	}
	return ex, nil
}

func (s *Service) DeleteCalendarException(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM school_calendar_exceptions WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("calendar exception")
	}
	return nil
}

func (s *Service) loadCalendarException(ctx context.Context, tenantID, id string) (school.CalendarException, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, exception_date::text, kind, route_id, alt_route_id, name, notes, created_at, updated_at
		FROM school_calendar_exceptions WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	ex, err := scanCalendarException(row)
	if err != nil {
		if errors.As(err, new(*apperr.Error)) {
			return school.CalendarException{}, err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return school.CalendarException{}, apperr.NotFound("calendar exception")
		}
		return school.CalendarException{}, err
	}
	return ex, nil
}

func scanCalendarException(row interface {
	Scan(dest ...any) error
}) (school.CalendarException, error) {
	var ex school.CalendarException
	err := row.Scan(
		&ex.ID, &ex.TenantID, &ex.Date, &ex.Kind, &ex.RouteID, &ex.AltRouteID,
		&ex.Name, &ex.Notes, &ex.CreatedAt, &ex.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return school.CalendarException{}, apperr.NotFound("calendar exception")
		}
		return school.CalendarException{}, err
	}
	return ex, nil
}

// exceptionForAssignment returns the highest-precedence exception for a run date + route.
// Route-specific wins over tenant-wide (empty route_id).
func (s *Service) exceptionForAssignment(ctx context.Context, tenantID, routeID, dateStr string) (*school.CalendarException, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, exception_date::text, kind, route_id, alt_route_id, name, notes, created_at, updated_at
		FROM school_calendar_exceptions
		WHERE tenant_id=$1 AND exception_date=$2::date AND (route_id=$3 OR route_id='')
		ORDER BY CASE WHEN route_id='' THEN 1 ELSE 0 END ASC
		LIMIT 2`, tenantID, dateStr, routeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var best *school.CalendarException
	for rows.Next() {
		ex, err := scanCalendarException(rows)
		if err != nil {
			return nil, err
		}
		cp := ex
		best = &cp
		break
	}
	return best, rows.Err()
}
