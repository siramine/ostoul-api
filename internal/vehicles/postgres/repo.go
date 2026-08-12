package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type VehicleRepo struct{ Pool *pgxpool.Pool }

const vehicleColumns = `id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at,
	vin, class_id, group_id, fuel_type, year, color, notes, photo_key, COALESCE(hitch_asset_id,''), COALESCE(branch_id,''), deleted_at,
	COALESCE(school_position_source,'')`

func scanVehicle(scan func(dest ...any) error) (vehicles.Vehicle, error) {
	var v vehicles.Vehicle
	err := scan(
		&v.ID, &v.TenantID, &v.FleetID, &v.Plate, &v.Model, &v.Status, &v.DeviceID, &v.DriverID, &v.UpdatedAt,
		&v.VIN, &v.ClassID, &v.GroupID, &v.FuelType, &v.Year, &v.Color, &v.Notes, &v.PhotoKey, &v.HitchAssetID, &v.BranchID, &v.DeletedAt,
		&v.SchoolPositionSource,
	)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if v.PhotoKey != "" {
		v.PhotoURL = "/api/v1/files/vehicle/" + v.ID + "/photo"
	}
	return v, nil
}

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
		INSERT INTO vehicles (id, tenant_id, fleet_id, plate, model, status, device_id, driver_id, updated_at,
			vin, class_id, group_id, fuel_type, year, color, notes, photo_key, branch_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		v.ID, v.TenantID, v.FleetID, v.Plate, v.Model, v.Status, v.DeviceID, v.DriverID, v.UpdatedAt,
		v.VIN, v.ClassID, v.GroupID, v.FuelType, v.Year, v.Color, v.Notes, v.PhotoKey, v.BranchID)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if v.PhotoKey != "" {
		v.PhotoURL = "/api/v1/files/vehicle/" + v.ID + "/photo"
	}
	return v, nil
}

func (r *VehicleRepo) Get(ctx context.Context, tenantID, id string) (vehicles.Vehicle, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+vehicleColumns+`
		FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	v, err := scanVehicle(row.Scan)
	if err != nil {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	return v, nil
}

func (r *VehicleRepo) List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[vehicles.Vehicle], error) {
	return r.ListFiltered(ctx, tenantID, p, vehicles.ListFilter{})
}

func (r *VehicleRepo) ListFiltered(ctx context.Context, tenantID string, p paging.Params, f vehicles.ListFilter) (paging.Result[vehicles.Vehicle], error) {
	p = p.Normalize()
	where := `tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if !f.IncludeDeleted {
		where += ` AND deleted_at IS NULL`
	}
	if f.BranchID != "" {
		where += fmt.Sprintf(` AND branch_id=$%d`, n)
		args = append(args, f.BranchID)
		n++
	} else if f.BranchIDs != nil {
		ids := *f.BranchIDs
		if len(ids) == 0 {
			where += ` AND (branch_id='' OR branch_id IS NULL)`
		} else {
			where += fmt.Sprintf(` AND (branch_id='' OR branch_id = ANY($%d))`, n)
			args = append(args, ids)
			n++
		}
	}
	var total int
	_ = r.Pool.QueryRow(ctx, `SELECT count(*) FROM vehicles WHERE `+where, args...).Scan(&total)
	args = append(args, p.PageSize, p.Offset())
	rows, err := r.Pool.Query(ctx, fmt.Sprintf(`
		SELECT `+vehicleColumns+`
		FROM vehicles WHERE %s ORDER BY updated_at DESC LIMIT $%d OFFSET $%d`, where, n, n+1), args...)
	if err != nil {
		return paging.Result[vehicles.Vehicle]{}, err
	}
	defer rows.Close()
	items := make([]vehicles.Vehicle, 0)
	for rows.Next() {
		v, err := scanVehicle(rows.Scan)
		if err != nil {
			return paging.Result[vehicles.Vehicle]{}, err
		}
		items = append(items, v)
	}
	return paging.NewResult(items, total, p), rows.Err()
}

func (r *VehicleRepo) Update(ctx context.Context, v vehicles.Vehicle) (vehicles.Vehicle, error) {
	v.UpdatedAt = time.Now().UTC()
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicles SET fleet_id=$3, plate=$4, model=$5, status=$6, device_id=$7, driver_id=$8, updated_at=$9,
			vin=$10, class_id=$11, group_id=$12, fuel_type=$13, year=$14, color=$15, notes=$16, photo_key=$17, branch_id=$18,
			school_position_source=$19
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		v.ID, v.TenantID, v.FleetID, v.Plate, v.Model, v.Status, v.DeviceID, v.DriverID, v.UpdatedAt,
		v.VIN, v.ClassID, v.GroupID, v.FuelType, v.Year, v.Color, v.Notes, v.PhotoKey, v.BranchID, v.SchoolPositionSource)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if tag.RowsAffected() == 0 {
		return vehicles.Vehicle{}, apperr.NotFound("vehicle")
	}
	if v.PhotoKey != "" {
		v.PhotoURL = "/api/v1/files/vehicle/" + v.ID + "/photo"
	}
	return v, nil
}

func (r *VehicleRepo) SetPhotoKey(ctx context.Context, tenantID, id, photoKey string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicles SET photo_key=$3, updated_at=now() WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		id, tenantID, photoKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle")
	}
	return nil
}

func (r *VehicleRepo) SoftDelete(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicles SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle")
	}
	return nil
}

func (r *VehicleRepo) Restore(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicles SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle")
	}
	return nil
}

type VehicleService struct{ Repo *VehicleRepo }

func (s *VehicleService) Create(ctx context.Context, tenantID string, in vehicles.CreateInput) (vehicles.Vehicle, error) {
	v, err := s.Repo.Create(ctx, vehicles.Vehicle{
		TenantID: tenantID,
		FleetID:  in.FleetID,
		BranchID: in.BranchID,
		Plate:    in.Plate,
		Model:    in.Model,
		VIN:      in.VIN,
		ClassID:  in.ClassID,
		GroupID:  in.GroupID,
		DeviceID: in.DeviceID,
		FuelType: in.FuelType,
		Year:     in.Year,
		Color:    in.Color,
		Notes:    in.Notes,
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
func (s *VehicleService) ListFiltered(ctx context.Context, tenantID string, p paging.Params, f vehicles.ListFilter) (paging.Result[vehicles.Vehicle], error) {
	return s.Repo.ListFiltered(ctx, tenantID, p, f)
}
func (s *VehicleService) Update(ctx context.Context, tenantID, id string, in vehicles.UpdateInput) (vehicles.Vehicle, error) {
	v, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return vehicles.Vehicle{}, err
	}
	if in.FleetID != "" {
		v.FleetID = in.FleetID
	}
	if in.BranchID != nil {
		v.BranchID = *in.BranchID
	}
	if in.Plate != "" {
		v.Plate = in.Plate
	}
	if in.Model != "" {
		v.Model = in.Model
	}
	if in.VIN != "" {
		v.VIN = in.VIN
	}
	if in.ClassID != "" {
		v.ClassID = in.ClassID
	}
	if in.GroupID != "" {
		v.GroupID = in.GroupID
	}
	if in.DeviceID != "" {
		v.DeviceID = in.DeviceID
	}
	if in.FuelType != "" {
		v.FuelType = in.FuelType
	}
	if in.Year != nil {
		v.Year = *in.Year
	}
	if in.Color != "" {
		v.Color = in.Color
	}
	if in.Notes != "" {
		v.Notes = in.Notes
	}
	if in.SchoolPositionSource != nil {
		raw := strings.TrimSpace(*in.SchoolPositionSource)
		if raw == "" {
			v.SchoolPositionSource = ""
		} else {
			switch strings.ToLower(raw) {
			case "tracker", "phone", "hybrid":
				v.SchoolPositionSource = strings.ToLower(raw)
			default:
				return vehicles.Vehicle{}, apperr.Validation(
					"schoolPositionSource must be tracker, phone, hybrid, or empty",
					apperr.FieldIssue{Field: "schoolPositionSource", Issue: "invalid"},
				)
			}
		}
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

func (s *VehicleService) SetPhotoKey(ctx context.Context, tenantID, id, photoKey string) (vehicles.Vehicle, error) {
	if err := s.Repo.SetPhotoKey(ctx, tenantID, id, photoKey); err != nil {
		return vehicles.Vehicle{}, err
	}
	return s.Repo.Get(ctx, tenantID, id)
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
	defer func() { _ = tx.Rollback(ctx) }()

	if driverID != "" {
		var exists string
		err = tx.QueryRow(ctx, `SELECT id FROM drivers WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, driverID, tenantID).Scan(&exists)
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
			UPDATE drivers SET vehicle_plate=$3 WHERE id=$1 AND tenant_id=$2`,
			driverID, tenantID, v.Plate)
		if err != nil {
			return vehicles.Vehicle{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return vehicles.Vehicle{}, err
	}
	return s.Repo.Get(ctx, tenantID, vehicleID)
}

func (s *VehicleService) SoftDelete(ctx context.Context, tenantID, id string) error {
	return s.Repo.SoftDelete(ctx, tenantID, id)
}

func (s *VehicleService) Restore(ctx context.Context, tenantID, id string) error {
	return s.Repo.Restore(ctx, tenantID, id)
}
