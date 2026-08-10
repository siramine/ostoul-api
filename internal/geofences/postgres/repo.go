package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type GeofenceRepo struct{ Pool *pgxpool.Pool }

const geofenceColumns = `id, tenant_id, name, shape, active, center_lat, center_lng, radius_m, ring, deleted_at`

func (r *GeofenceRepo) List(ctx context.Context, tenantID string) ([]geofences.Geofence, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT `+geofenceColumns+`
		FROM geofences WHERE tenant_id=$1 AND deleted_at IS NULL ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGeofences(rows)
}

func (r *GeofenceRepo) ListActive(ctx context.Context, tenantID string) ([]geofences.Geofence, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT `+geofenceColumns+`
		FROM geofences WHERE tenant_id=$1 AND active=true AND deleted_at IS NULL`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGeofences(rows)
}

func (r *GeofenceRepo) Get(ctx context.Context, tenantID, id string) (geofences.Geofence, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT `+geofenceColumns+`
		FROM geofences WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return geofences.Geofence{}, err
	}
	defer rows.Close()
	items, err := scanGeofences(rows)
	if err != nil || len(items) == 0 {
		return geofences.Geofence{}, apperr.NotFound("geofence")
	}
	return items[0], nil
}

func (r *GeofenceRepo) Create(ctx context.Context, g geofences.Geofence) (geofences.Geofence, error) {
	if g.ID == "" {
		g.ID = ids.New("gf")
	}
	ring, _ := json.Marshal(g.Ring)
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO geofences (id, tenant_id, name, shape, active, center_lat, center_lng, radius_m, ring)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		g.ID, g.TenantID, g.Name, g.Shape, g.Active, g.CenterLat, g.CenterLng, g.RadiusM, ring)
	return g, err
}

func (r *GeofenceRepo) Update(ctx context.Context, g geofences.Geofence) (geofences.Geofence, error) {
	ring, _ := json.Marshal(g.Ring)
	tag, err := r.Pool.Exec(ctx, `
		UPDATE geofences SET name=$3, shape=$4, active=$5, center_lat=$6, center_lng=$7, radius_m=$8, ring=$9
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		g.ID, g.TenantID, g.Name, g.Shape, g.Active, g.CenterLat, g.CenterLng, g.RadiusM, ring)
	if err != nil {
		return geofences.Geofence{}, err
	}
	if tag.RowsAffected() == 0 {
		return geofences.Geofence{}, apperr.NotFound("geofence")
	}
	return g, nil
}

func (r *GeofenceRepo) Delete(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE geofences SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("geofence")
	}
	return nil
}

func (r *GeofenceRepo) Restore(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE geofences SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("geofence")
	}
	return nil
}

type GeofenceService struct{ Repo *GeofenceRepo }

func (s *GeofenceService) List(ctx context.Context, tenantID string) ([]geofences.Geofence, error) {
	return s.Repo.List(ctx, tenantID)
}
func (s *GeofenceService) Get(ctx context.Context, tenantID, id string) (geofences.Geofence, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *GeofenceService) Create(ctx context.Context, tenantID string, in geofences.CreateInput) (geofences.Geofence, error) {
	return s.Repo.Create(ctx, geofences.Geofence{
		TenantID: tenantID, Name: in.Name, Shape: in.Shape, Active: true,
		CenterLat: in.CenterLat, CenterLng: in.CenterLng, RadiusM: in.RadiusM, Ring: in.Ring,
	})
}
func (s *GeofenceService) Update(ctx context.Context, tenantID, id string, in geofences.CreateInput) (geofences.Geofence, error) {
	g, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return geofences.Geofence{}, err
	}
	if in.Name != "" {
		g.Name = in.Name
	}
	if in.Shape != "" {
		g.Shape = in.Shape
	}
	if in.CenterLat != nil {
		g.CenterLat = in.CenterLat
	}
	if in.CenterLng != nil {
		g.CenterLng = in.CenterLng
	}
	if in.RadiusM != nil {
		g.RadiusM = in.RadiusM
	}
	if in.Ring != nil {
		g.Ring = in.Ring
	}
	return s.Repo.Update(ctx, g)
}
func (s *GeofenceService) Delete(ctx context.Context, tenantID, id string) error {
	return s.Repo.Delete(ctx, tenantID, id)
}
func (s *GeofenceService) Restore(ctx context.Context, tenantID, id string) error {
	return s.Repo.Restore(ctx, tenantID, id)
}
func (s *GeofenceService) SetActive(ctx context.Context, tenantID, id string, active bool) (geofences.Geofence, error) {
	g, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return geofences.Geofence{}, err
	}
	g.Active = active
	return s.Repo.Update(ctx, g)
}

func scanGeofences(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]geofences.Geofence, error) {
	out := make([]geofences.Geofence, 0)
	for rows.Next() {
		var g geofences.Geofence
		var ring []byte
		if err := rows.Scan(&g.ID, &g.TenantID, &g.Name, &g.Shape, &g.Active, &g.CenterLat, &g.CenterLng, &g.RadiusM, &ring, &g.DeletedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(ring, &g.Ring)
		out = append(out, g)
	}
	return out, rows.Err()
}
