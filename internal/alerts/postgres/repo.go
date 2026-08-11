package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

type AlertRepo struct{ Pool *pgxpool.Pool }

const alertSelect = `
	SELECT a.id, a.tenant_id, a.severity, a.type, a.vehicle_id, a.status, a.assigned_to, a.created_at,
	       a.acknowledged_at, a.resolved_at, a.acknowledged_by, a.resolved_by,
	       COALESCE(a.notes, ''), a.lat, a.lng,
	       COALESCE(v.plate, ''),
	       COALESCE(d.name, ''),
	       COALESCE((
	         SELECT p.attributes->>'city' FROM positions p
	         WHERE p.tenant_id=a.tenant_id AND p.vehicle_id=a.vehicle_id AND a.vehicle_id <> ''
	         ORDER BY p.recorded_at DESC LIMIT 1
	       ), '')
	FROM alerts a
	LEFT JOIN vehicles v ON v.id = a.vehicle_id AND v.tenant_id = a.tenant_id
	LEFT JOIN drivers d ON d.id = v.driver_id AND d.tenant_id = a.tenant_id
`

func scanAlert(row pgx.Row) (alerts.Alert, error) {
	var a alerts.Alert
	var ackAt, resAt *time.Time
	err := row.Scan(
		&a.ID, &a.TenantID, &a.Severity, &a.Type, &a.VehicleID, &a.Status, &a.AssignedTo, &a.CreatedAt,
		&ackAt, &resAt, &a.AcknowledgedBy, &a.ResolvedBy, &a.Notes, &a.Lat, &a.Lng,
		&a.Plate, &a.DriverName, &a.City,
	)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.AcknowledgedAt = ackAt
	a.ResolvedAt = resAt
	a.Time = a.CreatedAt
	if a.Location == "" {
		if a.City != "" {
			a.Location = a.City
		} else if a.VehicleID != "" {
			a.Location = a.VehicleID
		}
	}
	return a, nil
}

func (r *AlertRepo) Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error) {
	if a.ID == "" {
		a.ID = ids.New("al")
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	a.Time = a.CreatedAt
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO alerts (id, tenant_id, severity, type, vehicle_id, status, assigned_to, created_at,
			acknowledged_at, resolved_at, acknowledged_by, resolved_by, notes, lat, lng)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		a.ID, a.TenantID, a.Severity, a.Type, a.VehicleID, a.Status, a.AssignedTo, a.CreatedAt,
		a.AcknowledgedAt, a.ResolvedAt, a.AcknowledgedBy, a.ResolvedBy, a.Notes, a.Lat, a.Lng)
	return a, err
}

func (r *AlertRepo) Get(ctx context.Context, tenantID, id string) (alerts.Alert, error) {
	a, err := scanAlert(r.Pool.QueryRow(ctx, alertSelect+`
		WHERE a.id=$1 AND a.tenant_id=$2`, id, tenantID))
	if err != nil {
		return alerts.Alert{}, apperr.NotFound("alert")
	}
	return a, nil
}

func (r *AlertRepo) List(ctx context.Context, tenantID string, p paging.Params, status alerts.Status) (paging.Result[alerts.Alert], error) {
	p = p.Normalize()
	args := []any{tenantID}
	where := `WHERE a.tenant_id=$1`
	countWhere := `WHERE tenant_id=$1`
	if status != "" {
		args = append(args, string(status))
		where += ` AND a.status=$2`
		countWhere += ` AND status=$2`
	}
	var total int
	_ = r.Pool.QueryRow(ctx, `SELECT count(*) FROM alerts `+countWhere, args...).Scan(&total)
	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	args = append(args, p.PageSize, p.Offset())
	rows, err := r.Pool.Query(ctx, alertSelect+`
		`+where+fmt.Sprintf(` ORDER BY a.created_at DESC LIMIT $%d OFFSET $%d`, limitIdx, offsetIdx),
		args...)
	if err != nil {
		return paging.Result[alerts.Alert]{}, err
	}
	defer rows.Close()
	items := make([]alerts.Alert, 0)
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return paging.Result[alerts.Alert]{}, err
		}
		items = append(items, a)
	}
	return paging.NewResult(items, total, p), rows.Err()
}

func (r *AlertRepo) Update(ctx context.Context, a alerts.Alert) (alerts.Alert, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE alerts SET severity=$3, type=$4, vehicle_id=$5, status=$6, assigned_to=$7,
			acknowledged_at=$8, resolved_at=$9, acknowledged_by=$10, resolved_by=$11, notes=$12
		WHERE id=$1 AND tenant_id=$2`,
		a.ID, a.TenantID, a.Severity, a.Type, a.VehicleID, a.Status, a.AssignedTo,
		a.AcknowledgedAt, a.ResolvedAt, a.AcknowledgedBy, a.ResolvedBy, a.Notes)
	if err != nil {
		return alerts.Alert{}, err
	}
	if tag.RowsAffected() == 0 {
		return alerts.Alert{}, apperr.NotFound("alert")
	}
	a.Time = a.CreatedAt
	return a, nil
}

// ListRecent returns the newest alerts (enriched) for overview.
func (r *AlertRepo) ListRecent(ctx context.Context, tenantID string, limit int) ([]alerts.Alert, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.Pool.Query(ctx, alertSelect+`
		WHERE a.tenant_id=$1 ORDER BY a.created_at DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]alerts.Alert, 0)
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

type AlertService struct{ Repo *AlertRepo }

func (s *AlertService) List(ctx context.Context, tenantID string, p paging.Params, status alerts.Status) (paging.Result[alerts.Alert], error) {
	return s.Repo.List(ctx, tenantID, p, status)
}
func (s *AlertService) Get(ctx context.Context, tenantID, id string) (alerts.Alert, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *AlertService) Acknowledge(ctx context.Context, tenantID, id, actorID string) (alerts.Alert, error) {
	a, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	now := time.Now().UTC()
	a.Status = alerts.StatusAcknowledged
	a.AssignedTo = actorID
	a.AcknowledgedAt = &now
	a.AcknowledgedBy = actorID
	return s.Repo.Update(ctx, a)
}
func (s *AlertService) Resolve(ctx context.Context, tenantID, id, actorID string) (alerts.Alert, error) {
	a, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	now := time.Now().UTC()
	a.Status = alerts.StatusResolved
	if a.AssignedTo == "" {
		a.AssignedTo = actorID
	}
	if a.AcknowledgedAt == nil {
		a.AcknowledgedAt = &now
		a.AcknowledgedBy = actorID
	}
	a.ResolvedAt = &now
	a.ResolvedBy = actorID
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

func (s *AlertService) SetNotes(ctx context.Context, tenantID, id, notes string) (alerts.Alert, error) {
	a, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return alerts.Alert{}, err
	}
	a.Notes = notes
	return s.Repo.Update(ctx, a)
}
