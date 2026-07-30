package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type VehicleRepo struct{ Pool *pgxpool.Pool }

func (r *VehicleRepo) Create(ctx context.Context, v vehicles.Vehicle) (vehicles.Vehicle, error) {
	if v.ID == "" {
		v.ID = ids.New("veh")
	}
	if v.UpdatedAt.IsZero() {
		v.UpdatedAt = time.Now().UTC()
	}
	if v.Status == "" {
		v.Status = vehicles.StatusOffline
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		v.ID, v.TenantID, v.FleetID, v.Plate, v.Model, v.Status, v.DeviceID, v.DriverID, v.UpdatedAt)
	return v, err
}

func (r *VehicleRepo) Get(ctx context.Context, tenantID, id string) (vehicles.Vehicle, error) {
	var v vehicles.Vehicle
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at
		FROM vehicles WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&v.ID, &v.TenantID, &v.FleetID, &v.Plate, &v.Model, &v.Status, &v.DeviceID, &v.DriverID, &v.UpdatedAt)
	if err != nil {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	return v, nil
}

func (r *VehicleRepo) List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[vehicles.Vehicle], error) {
	p = p.Normalize()
	var total int
	_ = r.Pool.QueryRow(ctx, `SELECT count(*) FROM vehicles WHERE tenant_id=$1`, tenantID).Scan(&total)
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at
		FROM vehicles WHERE tenant_id=$1 ORDER BY updated_at DESC LIMIT $2 OFFSET $3`,
		tenantID, p.PageSize, p.Offset())
	if err != nil {
		return paging.Result[vehicles.Vehicle]{}, err
	}
	defer rows.Close()
	items := make([]vehicles.Vehicle, 0)
	for rows.Next() {
		var v vehicles.Vehicle
		if err := rows.Scan(&v.ID, &v.TenantID, &v.FleetID, &v.Plate, &v.Model, &v.Status, &v.DeviceID, &v.DriverID, &v.UpdatedAt); err != nil {
			return paging.Result[vehicles.Vehicle]{}, err
		}
		items = append(items, v)
	}
	return paging.NewResult(items, total, p), rows.Err()
}

func (r *VehicleRepo) Update(ctx context.Context, v vehicles.Vehicle) (vehicles.Vehicle, error) {
	v.UpdatedAt = time.Now().UTC()
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicles SET fleet_id=$3, plate=$4, model=$5, status=$6, device_id=$7, driver_id=$8, updated_at=$9
		WHERE id=$1 AND tenant_id=$2`,
		v.ID, v.TenantID, v.FleetID, v.Plate, v.Model, v.Status, v.DeviceID, v.DriverID, v.UpdatedAt)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if tag.RowsAffected() == 0 {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	return v, nil
}

type VehicleService struct{ Repo *VehicleRepo }

func (s *VehicleService) Create(ctx context.Context, tenantID string, in vehicles.CreateInput) (vehicles.Vehicle, error) {
	v, err := s.Repo.Create(ctx, vehicles.Vehicle{
		TenantID: tenantID,
		FleetID:  in.FleetID,
		Plate:    in.Plate,
		Model:    in.Model,
		Status:   vehicles.StatusOffline,
	})
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	_, _ = s.Repo.Pool.Exec(ctx, `
		INSERT INTO vehicle_current_state (vehicle_id, tenant_id, presence, motion, updated_at)
		VALUES ($1,$2,'offline','parked',now())
		ON CONFLICT (vehicle_id) DO NOTHING`, v.ID, tenantID)
	return v, nil
}
func (s *VehicleService) Get(ctx context.Context, tenantID, id string) (vehicles.Vehicle, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *VehicleService) List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[vehicles.Vehicle], error) {
	return s.Repo.List(ctx, tenantID, p)
}
func (s *VehicleService) Update(ctx context.Context, tenantID, id string, in vehicles.UpdateInput) (vehicles.Vehicle, error) {
	v, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if in.FleetID != "" {
		v.FleetID = in.FleetID
	}
	if in.Plate != "" {
		v.Plate = in.Plate
	}
	if in.Model != "" {
		v.Model = in.Model
	}
	if in.DeviceID != "" {
		v.DeviceID = in.DeviceID
	}

	var overrideAction string // set | clear | ""
	if in.Status != "" {
		switch {
		case vehicles.IsOverrideStatus(in.Status):
			overrideAction = "set"
			v.Status = in.Status
		case in.Status == vehicles.StatusAuto:
			overrideAction = "clear"
		default:
			return vehicles.Vehicle{}, apperr.Validation(
				"status is telemetry-derived; use maintenance, critical, or auto",
				apperr.FieldIssue{Field: "status", Issue: "invalid"},
			)
		}
	}

	v, err = s.Repo.Update(ctx, v)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if overrideAction != "" {
		state := &StateStore{Pool: s.Repo.Pool}
		override := vehicles.Status("")
		if overrideAction == "set" {
			override = in.Status
		}
		if err := state.SetOverride(ctx, tenantID, id, override); err != nil {
			return vehicles.Vehicle{}, err
		}
		v, err = s.Repo.Get(ctx, tenantID, id)
		if err != nil {
			return vehicles.Vehicle{}, err
		}
	}
	return v, nil
}
func (s *VehicleService) AssignDriver(ctx context.Context, tenantID, vehicleID, driverID string) (vehicles.Vehicle, error) {
	v, err := s.Repo.Get(ctx, tenantID, vehicleID)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	defer tx.Rollback(ctx)

	if driverID != "" {
		var exists string
		err = tx.QueryRow(ctx, `SELECT id FROM drivers WHERE id=$1 AND tenant_id=$2`, driverID, tenantID).Scan(&exists)
		if err != nil {
			return vehicles.Vehicle{}, apperr.NotFound("driver")
		}
		_, err = tx.Exec(ctx, `
			UPDATE vehicles SET driver_id='', updated_at=now()
			WHERE tenant_id=$1 AND driver_id=$2 AND id<>$3`, tenantID, driverID, vehicleID)
		if err != nil {
			return vehicles.Vehicle{}, err
		}
	}
	if v.DriverID != "" && v.DriverID != driverID {
		_, _ = tx.Exec(ctx, `
			UPDATE drivers SET vehicle_plate=''
			WHERE id=$1 AND tenant_id=$2`, v.DriverID, tenantID)
	}
	v.DriverID = driverID
	v.UpdatedAt = time.Now().UTC()
	_, err = tx.Exec(ctx, `
		UPDATE vehicles SET driver_id=$3, updated_at=$4
		WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID, driverID, v.UpdatedAt)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if driverID != "" {
		_, err = tx.Exec(ctx, `
			UPDATE drivers SET vehicle_plate=$3
			WHERE id=$1 AND tenant_id=$2`, driverID, tenantID, v.Plate)
		if err != nil {
			return vehicles.Vehicle{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return vehicles.Vehicle{}, err
	}
	return v, nil
}
