package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/trips"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type TripRepo struct{ Pool *pgxpool.Pool }

func (r *TripRepo) Get(ctx context.Context, tenantID, id string) (trips.Trip, error) {
	var t trips.Trip
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km
		FROM trips WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&t.ID, &t.TenantID, &t.VehicleID, &t.DriverID, &t.Status, &t.StartedAt, &t.EndedAt, &t.DistanceKm)
	if err != nil {
		return trips.Trip{}, apperr.NotFound("trip")
	}
	return t, nil
}

func (r *TripRepo) List(ctx context.Context, tenantID string) ([]trips.Trip, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km
		FROM trips WHERE tenant_id=$1 ORDER BY started_at DESC LIMIT 200`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]trips.Trip, 0)
	for rows.Next() {
		var t trips.Trip
		if err := rows.Scan(&t.ID, &t.TenantID, &t.VehicleID, &t.DriverID, &t.Status, &t.StartedAt, &t.EndedAt, &t.DistanceKm); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *TripRepo) GetActive(ctx context.Context, tenantID, vehicleID string) (trips.Trip, error) {
	var t trips.Trip
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km
		FROM trips WHERE tenant_id=$1 AND vehicle_id=$2 AND status='active'
		ORDER BY started_at DESC LIMIT 1`, tenantID, vehicleID).
		Scan(&t.ID, &t.TenantID, &t.VehicleID, &t.DriverID, &t.Status, &t.StartedAt, &t.EndedAt, &t.DistanceKm)
	if err != nil {
		return trips.Trip{}, apperr.NotFound("trip")
	}
	return t, nil
}

func (r *TripRepo) Create(ctx context.Context, t trips.Trip) (trips.Trip, error) {
	if t.ID == "" {
		t.ID = ids.New("trip")
	}
	if t.StartedAt.IsZero() {
		t.StartedAt = time.Now().UTC()
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO trips (id, tenant_id, vehicle_id, driver_id, status, started_at, ended_at, distance_km)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		t.ID, t.TenantID, t.VehicleID, t.DriverID, t.Status, t.StartedAt, t.EndedAt, t.DistanceKm)
	return t, err
}

func (r *TripRepo) Update(ctx context.Context, t trips.Trip) (trips.Trip, error) {
	_, err := r.Pool.Exec(ctx, `
		UPDATE trips SET status=$3, ended_at=$4, distance_km=$5 WHERE id=$1 AND tenant_id=$2`,
		t.ID, t.TenantID, t.Status, t.EndedAt, t.DistanceKm)
	return t, err
}

type TripService struct{ Repo *TripRepo }

func (s *TripService) Get(ctx context.Context, tenantID, id string) (trips.Trip, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *TripService) List(ctx context.Context, tenantID string) ([]trips.Trip, error) {
	return s.Repo.List(ctx, tenantID)
}
