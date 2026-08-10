package postgres

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/fleets"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type FleetRepo struct{ Pool *pgxpool.Pool }

const fleetColumns = `id, tenant_id, name, region, deleted_at`

func scanFleet(scan func(dest ...any) error) (fleets.Fleet, error) {
	var f fleets.Fleet
	err := scan(&f.ID, &f.TenantID, &f.Name, &f.Region, &f.DeletedAt)
	if err != nil {
		return fleets.Fleet{}, err
	}
	return f, nil
}

func (r *FleetRepo) Create(ctx context.Context, f fleets.Fleet) (fleets.Fleet, error) {
	if f.ID == "" {
		f.ID = ids.New("flt")
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO fleets (id, tenant_id, name, region) VALUES ($1,$2,$3,$4)`,
		f.ID, f.TenantID, f.Name, f.Region)
	return f, err
}

func (r *FleetRepo) Get(ctx context.Context, tenantID, id string) (fleets.Fleet, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+fleetColumns+` FROM fleets WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	f, err := scanFleet(row.Scan)
	if err != nil {
		return fleets.Fleet{}, apperr.NotFound("fleet")
	}
	return f, nil
}

func (r *FleetRepo) List(ctx context.Context, tenantID string) ([]fleets.Fleet, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT `+fleetColumns+` FROM fleets WHERE tenant_id=$1 AND deleted_at IS NULL ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []fleets.Fleet
	for rows.Next() {
		f, err := scanFleet(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *FleetRepo) Update(ctx context.Context, f fleets.Fleet) (fleets.Fleet, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE fleets SET name=$3, region=$4 WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		f.ID, f.TenantID, f.Name, f.Region)
	if err != nil {
		return fleets.Fleet{}, err
	}
	if tag.RowsAffected() == 0 {
		return fleets.Fleet{}, apperr.NotFound("fleet")
	}
	return f, nil
}

func (r *FleetRepo) Delete(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE fleets SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("fleet")
	}
	return nil
}

func (r *FleetRepo) Restore(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE fleets SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("fleet")
	}
	return nil
}

// Service wraps the repository.
type FleetService struct{ Repo *FleetRepo }

func (s *FleetService) Create(ctx context.Context, tenantID string, in fleets.CreateInput) (fleets.Fleet, error) {
	if strings.TrimSpace(in.Name) == "" {
		return fleets.Fleet{}, apperr.Validation("validation failed", apperr.FieldIssue{Field: "name", Issue: "required"})
	}
	return s.Repo.Create(ctx, fleets.Fleet{TenantID: tenantID, Name: in.Name, Region: in.Region})
}
func (s *FleetService) Get(ctx context.Context, tenantID, id string) (fleets.Fleet, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *FleetService) List(ctx context.Context, tenantID string) ([]fleets.Fleet, error) {
	return s.Repo.List(ctx, tenantID)
}
func (s *FleetService) Delete(ctx context.Context, tenantID, id string) error {
	return s.Repo.Delete(ctx, tenantID, id)
}
func (s *FleetService) Restore(ctx context.Context, tenantID, id string) error {
	return s.Repo.Restore(ctx, tenantID, id)
}
