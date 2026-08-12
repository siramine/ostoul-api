package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/compliancefiling"
	"github.com/ostoul/ostoul-api/internal/exports"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service persists compliance filings and links export_jobs artifacts.
type Service struct {
	Pool     *pgxpool.Pool
	Exports  exports.Store
	Renderer exports.Renderer
}

func (s *Service) Create(ctx context.Context, tenantID string, in compliancefiling.CreateInput) (compliancefiling.Filing, error) {
	in, err := compliancefiling.NormalizeCreate(in)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	now := time.Now().UTC()
	f := compliancefiling.Filing{
		ID:          ids.New("cfl"),
		TenantID:    tenantID,
		PeriodStart: in.PeriodStart,
		PeriodEnd:   in.PeriodEnd,
		Status:      compliancefiling.StatusDraft,
		Notes:       in.Notes,
		CreatedAt:   now.Format(time.RFC3339),
		UpdatedAt:   now.Format(time.RFC3339),
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO compliance_filings (
			id, tenant_id, period_start, period_end, status, notes, created_at, updated_at
		) VALUES ($1,$2,$3::date,$4::date,$5,$6,$7,$7)`,
		f.ID, tenantID, f.PeriodStart, f.PeriodEnd, f.Status, f.Notes, now)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	return f, nil
}

func (s *Service) List(ctx context.Context, tenantID string) ([]compliancefiling.Filing, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, tenant_id, period_start::text, period_end::text, status,
		       COALESCE(export_artifact_id,''), submitted_at,
		       COALESCE(external_ref,''), COALESCE(notes,''), created_at, updated_at
		FROM compliance_filings
		WHERE tenant_id=$1
		ORDER BY period_start DESC, created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]compliancefiling.Filing, 0)
	for rows.Next() {
		f, err := scanFiling(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (compliancefiling.Filing, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, period_start::text, period_end::text, status,
		       COALESCE(export_artifact_id,''), submitted_at,
		       COALESCE(external_ref,''), COALESCE(notes,''), created_at, updated_at
		FROM compliance_filings
		WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	f, err := scanFiling(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return compliancefiling.Filing{}, apperr.NotFound("compliance filing")
	}
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	return f, nil
}

func (s *Service) Package(ctx context.Context, tenantID, id string) (compliancefiling.Filing, error) {
	f, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	if !compliancefiling.CanPackage(f.Status) {
		return compliancefiling.Filing{}, apperr.Conflict("filing cannot be packaged from status " + f.Status)
	}
	if s.Exports == nil {
		return compliancefiling.Filing{}, apperr.Unavailable("exports unavailable")
	}
	filters, _ := json.Marshal(map[string]string{
		"periodStart": f.PeriodStart,
		"periodEnd":   f.PeriodEnd,
		"filingId":    f.ID,
	})
	job, err := s.Exports.Create(ctx, exports.Job{
		TenantID: tenantID,
		Resource: "ifta",
		Format:   "csv",
		Filters:  filters,
		Status:   "queued",
	})
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	if s.Renderer != nil {
		fileName, content, renderErr := s.Renderer.Render(ctx, tenantID, "ifta", "csv", filters)
		if renderErr != nil {
			_ = s.Exports.MarkFailed(ctx, job.ID, renderErr.Error())
			return compliancefiling.Filing{}, apperr.Internal("package render failed", renderErr)
		}
		if err := s.Exports.MarkReady(ctx, job.ID, fileName, content); err != nil {
			return compliancefiling.Filing{}, err
		}
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE compliance_filings
		SET status=$3, export_artifact_id=$4, updated_at=$5
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, compliancefiling.StatusPackaged, job.ID, now)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	return s.Get(ctx, tenantID, id)
}

func (s *Service) Submit(ctx context.Context, tenantID, id string, in compliancefiling.SubmitInput) (compliancefiling.Filing, error) {
	f, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	if !compliancefiling.CanSubmit(f.Status) {
		return compliancefiling.Filing{}, apperr.Conflict("filing cannot be submitted from status " + f.Status)
	}
	now := time.Now().UTC()
	ext := strings.TrimSpace(in.ExternalRef)
	notes := strings.TrimSpace(in.Notes)
	if notes == "" {
		notes = f.Notes
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE compliance_filings
		SET status=$3, submitted_at=$4, external_ref=$5, notes=$6, updated_at=$4
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, compliancefiling.StatusSubmitted, now, ext, notes)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	return s.Get(ctx, tenantID, id)
}

func (s *Service) Archive(ctx context.Context, tenantID, id string) (compliancefiling.Filing, error) {
	f, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	if !compliancefiling.CanArchive(f.Status) {
		return compliancefiling.Filing{}, apperr.Conflict("filing cannot be archived from status " + f.Status)
	}
	now := time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE compliance_filings SET status=$3, updated_at=$4
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, compliancefiling.StatusArchived, now)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	return s.Get(ctx, tenantID, id)
}

func (s *Service) Download(ctx context.Context, tenantID, id string) (string, []byte, error) {
	f, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return "", nil, err
	}
	if f.ExportArtifactID == "" {
		return "", nil, apperr.NotFound("export artifact")
	}
	if s.Exports == nil {
		return "", nil, apperr.Unavailable("exports unavailable")
	}
	return s.Exports.GetContent(ctx, tenantID, f.ExportArtifactID)
}

type scannable interface {
	Scan(dest ...any) error
}

func scanFiling(row scannable) (compliancefiling.Filing, error) {
	var f compliancefiling.Filing
	var submittedAt *time.Time
	var created, updated time.Time
	var artifact string
	err := row.Scan(
		&f.ID, &f.TenantID, &f.PeriodStart, &f.PeriodEnd, &f.Status,
		&artifact, &submittedAt, &f.ExternalRef, &f.Notes, &created, &updated,
	)
	if err != nil {
		return compliancefiling.Filing{}, err
	}
	f.ExportArtifactID = artifact
	f.CreatedAt = created.UTC().Format(time.RFC3339)
	f.UpdatedAt = updated.UTC().Format(time.RFC3339)
	if submittedAt != nil {
		f.SubmittedAt = submittedAt.UTC().Format(time.RFC3339)
	}
	if f.ExportArtifactID != "" && (f.Status == compliancefiling.StatusPackaged ||
		f.Status == compliancefiling.StatusSubmitted ||
		f.Status == compliancefiling.StatusArchived) {
		f.DownloadURL = "/api/v1/compliance/filings/" + f.ID + "/download"
	}
	// Normalize DATE::text which may include time in some drivers
	f.PeriodStart = trimDate(f.PeriodStart)
	f.PeriodEnd = trimDate(f.PeriodEnd)
	return f, nil
}

func trimDate(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}
