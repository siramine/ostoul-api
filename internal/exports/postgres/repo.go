package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/exports"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type JobRepo struct {
	Pool *pgxpool.Pool
}

func (r *JobRepo) Create(ctx context.Context, j exports.Job) (exports.Job, error) {
	if j.ID == "" {
		j.ID = ids.New("exp")
	}
	if j.Format == "" {
		j.Format = "csv"
	}
	if j.Status == "" {
		j.Status = "queued"
	}
	if len(j.Filters) == 0 {
		j.Filters = json.RawMessage("{}")
	}
	now := time.Now().UTC()
	j.CreatedAt = now.Format(time.RFC3339)
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO export_jobs (id, tenant_id, resource, format, filters, status, created_at)
		VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7)`,
		j.ID, j.TenantID, j.Resource, j.Format, string(j.Filters), j.Status, now)
	return j, err
}

func (r *JobRepo) Get(ctx context.Context, tenantID, id string) (exports.Job, error) {
	var j exports.Job
	var filters []byte
	var readyAt *time.Time
	var created time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, resource, format, filters, status, file_name, error, created_at, ready_at
		FROM export_jobs WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&j.ID, &j.TenantID, &j.Resource, &j.Format, &filters, &j.Status, &j.FileName, &j.Error, &created, &readyAt)
	if err != nil {
		return exports.Job{}, apperr.NotFound("export")
	}
	j.Filters = filters
	j.CreatedAt = created.UTC().Format(time.RFC3339)
	if readyAt != nil {
		j.ReadyAt = readyAt.UTC().Format(time.RFC3339)
	}
	if j.Status == "ready" {
		j.DownloadURL = "/api/v1/exports/" + j.ID + "/download"
	}
	return j, nil
}

func (r *JobRepo) GetContent(ctx context.Context, tenantID, id string) (string, []byte, error) {
	var fileName string
	var content []byte
	var status string
	err := r.Pool.QueryRow(ctx, `
		SELECT COALESCE(file_name,''), content, status
		FROM export_jobs WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&fileName, &content, &status)
	if err != nil {
		return "", nil, apperr.NotFound("export")
	}
	if status != "ready" || content == nil {
		return "", nil, apperr.NotFound("export file")
	}
	return fileName, content, nil
}

func (r *JobRepo) ClaimQueued(ctx context.Context, limit int) ([]exports.Job, error) {
	if limit <= 0 {
		limit = 5
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, tenant_id, resource, format, filters, status, created_at
		FROM export_jobs
		WHERE status = 'queued'
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []exports.Job
	var idsClaimed []string
	for rows.Next() {
		var j exports.Job
		var filters []byte
		var created time.Time
		if err := rows.Scan(&j.ID, &j.TenantID, &j.Resource, &j.Format, &filters, &j.Status, &created); err != nil {
			return nil, err
		}
		j.Filters = filters
		j.CreatedAt = created.UTC().Format(time.RFC3339)
		out = append(out, j)
		idsClaimed = append(idsClaimed, j.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(idsClaimed) == 0 {
		return nil, tx.Commit(ctx)
	}
	_, err = tx.Exec(ctx, `UPDATE export_jobs SET status='running' WHERE id = ANY($1)`, idsClaimed)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *JobRepo) MarkRunning(ctx context.Context, id string) error {
	_, err := r.Pool.Exec(ctx, `UPDATE export_jobs SET status='running' WHERE id=$1`, id)
	return err
}

func (r *JobRepo) MarkReady(ctx context.Context, id, fileName string, content []byte) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE export_jobs
		SET status='ready', file_name=$2, content=$3, ready_at=now(), error=''
		WHERE id=$1`, id, fileName, content)
	return err
}

func (r *JobRepo) MarkFailed(ctx context.Context, id, errMsg string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE export_jobs SET status='failed', error=$2, ready_at=now() WHERE id=$1`, id, errMsg)
	return err
}
