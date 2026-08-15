package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service implements waste.Service (O13 WM1–WM3).
type Service struct {
	Pool   *pgxpool.Pool
	Bus    eventbus.Bus
	Alerts AlertCreator
}

func (s *Service) ListContracts(ctx context.Context, tenantID string) ([]waste.Contract, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, name, municipality, code, reporting_period, sla_notes,
		       starts_on, ends_on, active, notes, created_at, updated_at
		FROM waste_contracts WHERE tenant_id=$1
		ORDER BY name ASC LIMIT 500`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]waste.Contract, 0)
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetContract(ctx context.Context, tenantID, id string) (waste.Contract, error) {
	return s.loadContract(ctx, tenantID, id)
}

func (s *Service) CreateContract(ctx context.Context, tenantID string, in waste.CreateContractInput) (waste.Contract, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return waste.Contract{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	starts, err := parseOptionalDate("startsOn", in.StartsOn)
	if err != nil {
		return waste.Contract{}, err
	}
	ends, err := parseOptionalDate("endsOn", in.EndsOn)
	if err != nil {
		return waste.Contract{}, err
	}
	if starts != nil && ends != nil && ends.Before(*starts) {
		return waste.Contract{}, apperr.Validation("endsOn before startsOn", apperr.FieldIssue{Field: "endsOn", Issue: "must be on or after startsOn"})
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	id := ids.New("wct")
	period := waste.NormalizeReportingPeriod(in.ReportingPeriod)
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO waste_contracts (
			id, tenant_id, name, municipality, code, reporting_period, sla_notes,
			starts_on, ends_on, active, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)`,
		id, tenantID, name, strings.TrimSpace(in.Municipality), strings.TrimSpace(in.Code),
		period, strings.TrimSpace(in.SLANotes), starts, ends, active, strings.TrimSpace(in.Notes), now,
	)
	if err != nil {
		return waste.Contract{}, err
	}
	return s.GetContract(ctx, tenantID, id)
}

func (s *Service) PatchContract(ctx context.Context, tenantID, id string, in waste.PatchContractInput) (waste.Contract, error) {
	c, err := s.loadContract(ctx, tenantID, id)
	if err != nil {
		return waste.Contract{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return waste.Contract{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		c.Name = v
	}
	if in.Municipality != nil {
		c.Municipality = strings.TrimSpace(*in.Municipality)
	}
	if in.Code != nil {
		c.Code = strings.TrimSpace(*in.Code)
	}
	if in.ReportingPeriod != nil {
		c.ReportingPeriod = waste.NormalizeReportingPeriod(*in.ReportingPeriod)
	}
	if in.SLANotes != nil {
		c.SLANotes = strings.TrimSpace(*in.SLANotes)
	}
	if in.StartsOn != nil {
		starts, err := parseOptionalDate("startsOn", *in.StartsOn)
		if err != nil {
			return waste.Contract{}, err
		}
		c.StartsOn = starts
	}
	if in.EndsOn != nil {
		ends, err := parseOptionalDate("endsOn", *in.EndsOn)
		if err != nil {
			return waste.Contract{}, err
		}
		c.EndsOn = ends
	}
	if c.StartsOn != nil && c.EndsOn != nil && c.EndsOn.Before(*c.StartsOn) {
		return waste.Contract{}, apperr.Validation("endsOn before startsOn", apperr.FieldIssue{Field: "endsOn", Issue: "must be on or after startsOn"})
	}
	if in.Active != nil {
		c.Active = *in.Active
	}
	if in.Notes != nil {
		c.Notes = strings.TrimSpace(*in.Notes)
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_contracts SET name=$3, municipality=$4, code=$5, reporting_period=$6, sla_notes=$7,
			starts_on=$8, ends_on=$9, active=$10, notes=$11, updated_at=$12
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, c.Name, c.Municipality, c.Code, c.ReportingPeriod, c.SLANotes,
		c.StartsOn, c.EndsOn, c.Active, c.Notes, now,
	)
	if err != nil {
		return waste.Contract{}, err
	}
	return s.GetContract(ctx, tenantID, id)
}

func (s *Service) ListRoutes(ctx context.Context, tenantID string, f waste.RouteListFilter) ([]waste.Route, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	q := `SELECT id, tenant_id, contract_id, name, code, default_vehicle_id, default_driver_id,
		weekday_mask, active, notes, created_at, updated_at
		FROM waste_routes WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if cid := strings.TrimSpace(f.ContractID); cid != "" {
		q += fmt.Sprintf(` AND contract_id=$%d`, n)
		args = append(args, cid)
		n++
	}
	if f.Active != nil {
		q += fmt.Sprintf(` AND active=$%d`, n)
		args = append(args, *f.Active)
		n++
	}
	q += fmt.Sprintf(` ORDER BY name ASC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]waste.Route, 0)
	for rows.Next() {
		rt, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rt)
	}
	return out, rows.Err()
}

func (s *Service) GetRoute(ctx context.Context, tenantID, id string) (waste.Route, error) {
	return s.loadRoute(ctx, tenantID, id)
}

func (s *Service) CreateRoute(ctx context.Context, tenantID string, in waste.CreateRouteInput) (waste.Route, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return waste.Route{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	contractID := strings.TrimSpace(in.ContractID)
	if contractID != "" {
		if _, err := s.loadContract(ctx, tenantID, contractID); err != nil {
			return waste.Route{}, err
		}
	}
	mask := waste.WeekdayWeekdays
	if in.WeekdayMask != nil {
		mask = waste.NormalizeWeekdayMask(*in.WeekdayMask)
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	now := time.Now().UTC()
	id := ids.New("wrt")
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO waste_routes (
			id, tenant_id, contract_id, name, code, default_vehicle_id, default_driver_id,
			weekday_mask, active, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11)`,
		id, tenantID, contractID, name, strings.TrimSpace(in.Code),
		strings.TrimSpace(in.DefaultVehicleID), strings.TrimSpace(in.DefaultDriverID),
		mask, active, strings.TrimSpace(in.Notes), now,
	)
	if err != nil {
		return waste.Route{}, err
	}
	return s.GetRoute(ctx, tenantID, id)
}

func (s *Service) PatchRoute(ctx context.Context, tenantID, id string, in waste.PatchRouteInput) (waste.Route, error) {
	rt, err := s.loadRoute(ctx, tenantID, id)
	if err != nil {
		return waste.Route{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return waste.Route{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		rt.Name = v
	}
	if in.ContractID != nil {
		cid := strings.TrimSpace(*in.ContractID)
		if cid != "" {
			if _, err := s.loadContract(ctx, tenantID, cid); err != nil {
				return waste.Route{}, err
			}
		}
		rt.ContractID = cid
	}
	if in.Code != nil {
		rt.Code = strings.TrimSpace(*in.Code)
	}
	if in.DefaultVehicleID != nil {
		rt.DefaultVehicleID = strings.TrimSpace(*in.DefaultVehicleID)
	}
	if in.DefaultDriverID != nil {
		rt.DefaultDriverID = strings.TrimSpace(*in.DefaultDriverID)
	}
	if in.WeekdayMask != nil {
		rt.WeekdayMask = waste.NormalizeWeekdayMask(*in.WeekdayMask)
	}
	if in.Active != nil {
		rt.Active = *in.Active
	}
	if in.Notes != nil {
		rt.Notes = strings.TrimSpace(*in.Notes)
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_routes SET contract_id=$3, name=$4, code=$5, default_vehicle_id=$6, default_driver_id=$7,
			weekday_mask=$8, active=$9, notes=$10, updated_at=$11
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, rt.ContractID, rt.Name, rt.Code, rt.DefaultVehicleID, rt.DefaultDriverID,
		rt.WeekdayMask, rt.Active, rt.Notes, now,
	)
	if err != nil {
		return waste.Route{}, err
	}
	return s.GetRoute(ctx, tenantID, id)
}

func (s *Service) ListStops(ctx context.Context, tenantID, routeID string) ([]waste.Stop, error) {
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, route_id, seq, name, geofence_id, lat, lng, radius_m, notes, created_at, updated_at
		FROM waste_stops WHERE tenant_id=$1 AND route_id=$2
		ORDER BY seq ASC, name ASC`, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]waste.Stop, 0)
	for rows.Next() {
		st, err := scanStop(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) GetStop(ctx context.Context, tenantID, stopID string) (waste.Stop, error) {
	return s.loadStop(ctx, tenantID, stopID)
}

func (s *Service) CreateStop(ctx context.Context, tenantID, routeID string, in waste.CreateStopInput) (waste.Stop, error) {
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return waste.Stop{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return waste.Stop{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	geofenceID := strings.TrimSpace(in.GeofenceID)
	if geofenceID != "" {
		if err := s.ensureGeofence(ctx, tenantID, geofenceID); err != nil {
			return waste.Stop{}, err
		}
	}
	hasPin := in.Lat != nil && in.Lng != nil
	if !hasPin && geofenceID == "" {
		return waste.Stop{}, apperr.Validation("geofenceId or lat/lng required", apperr.FieldIssue{Field: "geofenceId", Issue: "required"})
	}
	seq := 0
	if in.Seq != nil {
		seq = *in.Seq
	} else {
		var maxSeq *int
		_ = s.Pool.QueryRow(ctx, `
			SELECT MAX(seq) FROM waste_stops WHERE tenant_id=$1 AND route_id=$2`, tenantID, routeID,
		).Scan(&maxSeq)
		if maxSeq != nil {
			seq = *maxSeq + 1
		}
	}
	radius := 50
	if in.RadiusM != nil && *in.RadiusM > 0 {
		radius = *in.RadiusM
	}
	now := time.Now().UTC()
	id := ids.New("wsp")
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO waste_stops (
			id, tenant_id, route_id, seq, name, geofence_id, lat, lng, radius_m, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11)`,
		id, tenantID, routeID, seq, name, geofenceID, in.Lat, in.Lng, radius, strings.TrimSpace(in.Notes), now,
	)
	if err != nil {
		return waste.Stop{}, err
	}
	return s.GetStop(ctx, tenantID, id)
}

func (s *Service) PatchStop(ctx context.Context, tenantID, stopID string, in waste.PatchStopInput) (waste.Stop, error) {
	st, err := s.loadStop(ctx, tenantID, stopID)
	if err != nil {
		return waste.Stop{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return waste.Stop{}, apperr.Validation("name required", apperr.FieldIssue{Field: "name", Issue: "required"})
		}
		st.Name = v
	}
	if in.GeofenceID != nil {
		gid := strings.TrimSpace(*in.GeofenceID)
		if gid != "" {
			if err := s.ensureGeofence(ctx, tenantID, gid); err != nil {
				return waste.Stop{}, err
			}
		}
		st.GeofenceID = gid
	}
	if in.Lat != nil {
		st.Lat = in.Lat
	}
	if in.Lng != nil {
		st.Lng = in.Lng
	}
	if in.RadiusM != nil && *in.RadiusM > 0 {
		st.RadiusM = *in.RadiusM
	}
	if in.Notes != nil {
		st.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.Seq != nil {
		st.Seq = *in.Seq
	}
	hasPin := st.Lat != nil && st.Lng != nil
	if !hasPin && st.GeofenceID == "" {
		return waste.Stop{}, apperr.Validation("geofenceId or lat/lng required", apperr.FieldIssue{Field: "geofenceId", Issue: "required"})
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE waste_stops SET seq=$3, name=$4, geofence_id=$5, lat=$6, lng=$7, radius_m=$8, notes=$9, updated_at=$10
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, stopID, st.Seq, st.Name, st.GeofenceID, st.Lat, st.Lng, st.RadiusM, st.Notes, now,
	)
	if err != nil {
		return waste.Stop{}, err
	}
	return s.GetStop(ctx, tenantID, stopID)
}

func (s *Service) DeleteStop(ctx context.Context, tenantID, stopID string) error {
	st, err := s.loadStop(ctx, tenantID, stopID)
	if err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM waste_stops WHERE id=$1 AND tenant_id=$2`, stopID, tenantID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `
		SELECT id FROM waste_stops WHERE tenant_id=$1 AND route_id=$2 ORDER BY seq ASC, name ASC`,
		tenantID, st.RouteID,
	)
	if err != nil {
		return err
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i, id := range ids {
		if _, err := tx.Exec(ctx, `
			UPDATE waste_stops SET seq=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
			i, now, id, tenantID,
		); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) ReorderStops(ctx context.Context, tenantID, routeID string, in waste.ReorderStopsInput) ([]waste.Stop, error) {
	if _, err := s.loadRoute(ctx, tenantID, routeID); err != nil {
		return nil, err
	}
	if len(in.StopIDs) == 0 {
		return nil, apperr.Validation("stopIds required", apperr.FieldIssue{Field: "stopIds", Issue: "required"})
	}
	existing, err := s.ListStops(ctx, tenantID, routeID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]waste.Stop, len(existing))
	for _, st := range existing {
		byID[st.ID] = st
	}
	if len(in.StopIDs) != len(existing) {
		return nil, apperr.Validation("stopIds must include every stop on the route", apperr.FieldIssue{Field: "stopIds", Issue: "incomplete"})
	}
	seen := map[string]struct{}{}
	for _, id := range in.StopIDs {
		if _, ok := byID[id]; !ok {
			return nil, apperr.Validation("unknown stopId", apperr.FieldIssue{Field: "stopIds", Issue: "invalid"})
		}
		if _, dup := seen[id]; dup {
			return nil, apperr.Validation("duplicate stopId", apperr.FieldIssue{Field: "stopIds", Issue: "duplicate"})
		}
		seen[id] = struct{}{}
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	now := time.Now().UTC()
	for i, id := range in.StopIDs {
		if _, err := tx.Exec(ctx, `
			UPDATE waste_stops SET seq=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4 AND route_id=$5`,
			i, now, id, tenantID, routeID,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListStops(ctx, tenantID, routeID)
}

func (s *Service) loadContract(ctx context.Context, tenantID, id string) (waste.Contract, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, municipality, code, reporting_period, sla_notes,
		       starts_on, ends_on, active, notes, created_at, updated_at
		FROM waste_contracts WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	c, err := scanContract(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return waste.Contract{}, apperr.NotFound("waste contract")
	}
	return c, err
}

func (s *Service) loadRoute(ctx context.Context, tenantID, id string) (waste.Route, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, contract_id, name, code, default_vehicle_id, default_driver_id,
		       weekday_mask, active, notes, created_at, updated_at
		FROM waste_routes WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	rt, err := scanRoute(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return waste.Route{}, apperr.NotFound("waste route")
	}
	return rt, err
}

func (s *Service) loadStop(ctx context.Context, tenantID, id string) (waste.Stop, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, route_id, seq, name, geofence_id, lat, lng, radius_m, notes, created_at, updated_at
		FROM waste_stops WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	st, err := scanStop(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return waste.Stop{}, apperr.NotFound("waste stop")
	}
	return st, err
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

type scannable interface {
	Scan(dest ...any) error
}

func scanContract(row scannable) (waste.Contract, error) {
	var c waste.Contract
	err := row.Scan(
		&c.ID, &c.TenantID, &c.Name, &c.Municipality, &c.Code, &c.ReportingPeriod, &c.SLANotes,
		&c.StartsOn, &c.EndsOn, &c.Active, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
	)
	return c, err
}

func scanRoute(row scannable) (waste.Route, error) {
	var rt waste.Route
	err := row.Scan(
		&rt.ID, &rt.TenantID, &rt.ContractID, &rt.Name, &rt.Code,
		&rt.DefaultVehicleID, &rt.DefaultDriverID, &rt.WeekdayMask, &rt.Active, &rt.Notes,
		&rt.CreatedAt, &rt.UpdatedAt,
	)
	return rt, err
}

func scanStop(row scannable) (waste.Stop, error) {
	var st waste.Stop
	err := row.Scan(
		&st.ID, &st.TenantID, &st.RouteID, &st.Seq, &st.Name, &st.GeofenceID,
		&st.Lat, &st.Lng, &st.RadiusM, &st.Notes, &st.CreatedAt, &st.UpdatedAt,
	)
	return st, err
}

func parseOptionalDate(field, raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return nil, apperr.Validation(field+" must be YYYY-MM-DD", apperr.FieldIssue{Field: field, Issue: "format"})
	}
	u := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return &u, nil
}
