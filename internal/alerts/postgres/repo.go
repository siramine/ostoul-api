package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type AlertRepo struct{ Pool *pgxpool.Pool }

func (r *AlertRepo) Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error) {
	if a.ID == "" {
		a.ID = ids.New("al")
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		a.ID, a.TenantID, a.Severity, a.Type, a.VehicleID, a.Status, a.AssignedTo, a.CreatedAt)
	return a, err
}

func (r *AlertRepo) Get(ctx context.Context, tenantID, id string) (alerts.Alert, error) {
	var a alerts.Alert
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at
		FROM alerts WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&a.ID, &a.TenantID, &a.Severity, &a.Type, &a.VehicleID, &a.Status, &a.AssignedTo, &a.CreatedAt)
	if err != nil {
		return alerts.Alert{}, apperr.NotFound("alert")
	}
	return a, nil
}

func (r *AlertRepo) List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[alerts.Alert], error) {
	p = p.Normalize()
	var total int
	_ = r.Pool.QueryRow(ctx, `SELECT count(*) FROM alerts WHERE tenant_id=$1`, tenantID).Scan(&total)
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at
		FROM alerts WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		tenantID, p.PageSize, p.Offset())
	if err != nil {
		return paging.Result[alerts.Alert]{}, err
	}
	defer rows.Close()
	items := make([]alerts.Alert, 0)
	for rows.Next() {
		var a alerts.Alert
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Severity, &a.Type, &a.VehicleID, &a.Status, &a.AssignedTo, &a.CreatedAt); err != nil {
			return paging.Result[alerts.Alert]{}, err
		}
		items = append(items, a)
	}
	return paging.NewResult(items, total, p), rows.Err()
}

func (r *AlertRepo) Update(ctx context.Context, a alerts.Alert) (alerts.Alert, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE alerts SET severity=$3, type=$4, vehicle_id=$5, status=$6, assigned_to=$7
		WHERE id=$1 AND tenant_id=$2`,
		a.ID, a.TenantID, a.Severity, a.Type, a.VehicleID, a.Status, a.AssignedTo)
	if err != nil {
		return alerts.Alert{}, err
	}
	if tag.RowsAffected() == 0 {
		return alerts.Alert{}, apperr.NotFound("alert")
	}
	return a, nil
}

type AlertService struct{ Repo *AlertRepo }

func (s *AlertService) List(ctx context.Context, tenantID string, p paging.Params) (paging.Result[alerts.Alert], error) {
	return s.Repo.List(ctx, tenantID, p)
}
func (s *AlertService) Get(ctx context.Context, tenantID, id string) (alerts.Alert, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *AlertService) Acknowledge(ctx context.Context, tenantID, id, actorID string) (alerts.Alert, error) {
	a, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.Status = alerts.StatusAcknowledged
	a.AssignedTo = actorID
	return s.Repo.Update(ctx, a)
}
func (s *AlertService) Resolve(ctx context.Context, tenantID, id, actorID string) (alerts.Alert, error) {
	a, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.Status = alerts.StatusResolved
	if a.AssignedTo == "" {
		a.AssignedTo = actorID
	}
	return s.Repo.Update(ctx, a)
}
func (s *AlertService) Assign(ctx context.Context, tenantID, id, assignee string) (alerts.Alert, error) {
	a, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.AssignedTo = assignee
	return s.Repo.Update(ctx, a)
}
