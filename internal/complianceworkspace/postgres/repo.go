package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/complianceworkspace"
)

// Service computes COMP-11 compliance workspace read models.
type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) windowDays(ctx context.Context, tenantID string) int {
	days := complianceworkspace.DefaultExpiringDays
	_ = s.Pool.QueryRow(ctx, `
		SELECT days_before FROM driver_reminder_settings WHERE tenant_id=$1`, tenantID).Scan(&days)
	if days < 1 {
		days = complianceworkspace.DefaultExpiringDays
	}
	if days > 365 {
		days = 365
	}
	return days
}

func (s *Service) Summary(ctx context.Context, tenantID string) (complianceworkspace.Summary, error) {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	days := s.windowDays(ctx, tenantID)
	soon := now.AddDate(0, 0, days).Format("2006-01-02")

	out := complianceworkspace.Summary{
		AsOf:       now,
		WindowDays: days,
		TopIssues:  make([]complianceworkspace.Issue, 0),
	}

	_ = s.Pool.QueryRow(ctx, `
		SELECT
		  COALESCE(SUM(CASE WHEN expiry <> '' AND expiry < $2 THEN 1 ELSE 0 END),0),
		  COALESCE(SUM(CASE WHEN expiry <> '' AND expiry >= $2 AND expiry <= $3 THEN 1 ELSE 0 END),0),
		  COALESCE(SUM(CASE WHEN COALESCE(verification_status,'') NOT IN ('verified') THEN 1 ELSE 0 END),0)
		FROM compliance_docs WHERE tenant_id=$1`,
		tenantID, today, soon).Scan(&out.Documents.Expired, &out.Documents.ExpiringSoon, &out.Documents.Unverified)

	var drvDocExp, drvDocSoon int
	_ = s.Pool.QueryRow(ctx, `
		SELECT
		  COALESCE(SUM(CASE WHEN d.expiry <> '' AND d.expiry < $2 THEN 1 ELSE 0 END),0),
		  COALESCE(SUM(CASE WHEN d.expiry <> '' AND d.expiry >= $2 AND d.expiry <= $3 THEN 1 ELSE 0 END),0)
		FROM driver_documents d
		JOIN drivers dr ON dr.id=d.driver_id AND dr.tenant_id=d.tenant_id
		WHERE d.tenant_id=$1 AND dr.deleted_at IS NULL`,
		tenantID, today, soon).Scan(&drvDocExp, &drvDocSoon)
	out.Documents.Expired += drvDocExp
	out.Documents.ExpiringSoon += drvDocSoon

	_ = s.Pool.QueryRow(ctx, `
		SELECT
		  COALESCE(SUM(CASE WHEN license_expiry <> '' AND license_expiry < $2 THEN 1 ELSE 0 END),0),
		  COALESCE(SUM(CASE WHEN license_expiry <> '' AND license_expiry >= $2 AND license_expiry <= $3 THEN 1 ELSE 0 END),0)
		FROM drivers
		WHERE tenant_id=$1 AND deleted_at IS NULL
		  AND employment_status NOT IN ('terminated')`,
		tenantID, today, soon).Scan(&out.Licences.Expired, &out.Licences.ExpiringSoon)

	_ = s.Pool.QueryRow(ctx, `
		SELECT
		  COALESCE(SUM(CASE WHEN t.expires_at <> '' AND t.expires_at < $2 THEN 1 ELSE 0 END),0),
		  COALESCE(SUM(CASE WHEN t.expires_at <> '' AND t.expires_at >= $2 AND t.expires_at <= $3 THEN 1 ELSE 0 END),0)
		FROM driver_training t
		JOIN drivers dr ON dr.id=t.driver_id AND dr.tenant_id=t.tenant_id
		WHERE t.tenant_id=$1 AND dr.deleted_at IS NULL`,
		tenantID, today, soon).Scan(&out.Training.Expired, &out.Training.ExpiringSoon)

	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM dvir_submissions
		WHERE tenant_id=$1 AND blocks_dispatch=true
		  AND submitted_at > now() - interval '24 hours'`,
		tenantID).Scan(&out.DVIR.OpenOos)

	rows, err := s.Pool.Query(ctx, `
		SELECT status, count(*) FROM compliance_filings WHERE tenant_id=$1 GROUP BY status`, tenantID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return out, err
		}
		switch st {
		case "draft":
			out.Filings.Draft = n
		case "packaged":
			out.Filings.Packaged = n
		case "submitted":
			out.Filings.Submitted = n
		case "archived":
			out.Filings.Archived = n
		}
	}
	rows.Close()

	var requiredDriverTypes int
	_ = s.Pool.QueryRow(ctx, `
		SELECT count(*) FROM compliance_doc_types
		WHERE tenant_id=$1 AND required=true AND entity_type='driver'`, tenantID).Scan(&requiredDriverTypes)

	if requiredDriverTypes > 0 {
		_ = s.Pool.QueryRow(ctx, `
			SELECT count(*) FROM drivers d
			WHERE d.tenant_id=$1 AND d.deleted_at IS NULL
			  AND d.employment_status NOT IN ('terminated')
			  AND (
			    d.license_expiry = ''
			    OR NOT EXISTS (
			      SELECT 1 FROM driver_documents dd WHERE dd.tenant_id=d.tenant_id AND dd.driver_id=d.id
			    )
			  )`, tenantID).Scan(&out.Drivers.MissingQualification)
	} else {
		_ = s.Pool.QueryRow(ctx, `
			SELECT count(*) FROM drivers d
			WHERE d.tenant_id=$1 AND d.deleted_at IS NULL
			  AND d.employment_status NOT IN ('terminated')
			  AND d.license_expiry = ''`, tenantID).Scan(&out.Drivers.MissingQualification)
	}

	ready, err := s.InspectionReadiness(ctx, tenantID, complianceworkspace.InspectionOpts{})
	if err != nil {
		return out, err
	}
	out.Readiness = ready.Summary
	out.TopIssues = collectTopIssues(out, ready)
	return out, nil
}

func collectTopIssues(sum complianceworkspace.Summary, ready complianceworkspace.InspectionReadiness) []complianceworkspace.Issue {
	issues := make([]complianceworkspace.Issue, 0, 20)
	if sum.DVIR.OpenOos > 0 {
		issues = append(issues, complianceworkspace.Issue{
			Kind: "oos_dvir", Severity: "critical",
			Label:  fmt.Sprintf("%d out-of-service DVIR (24h)", sum.DVIR.OpenOos),
			Detail: "Vehicles with blocks_dispatch DVIR in the last 24 hours",
		})
	}
	if sum.Documents.Expired > 0 {
		issues = append(issues, complianceworkspace.Issue{
			Kind: "docs_expired", Severity: "high",
			Label: fmt.Sprintf("%d expired documents", sum.Documents.Expired),
		})
	}
	if sum.Licences.Expired > 0 {
		issues = append(issues, complianceworkspace.Issue{
			Kind: "licence_expired", Severity: "high",
			Label: fmt.Sprintf("%d expired driver licences", sum.Licences.Expired),
		})
	}
	if sum.Drivers.MissingQualification > 0 {
		issues = append(issues, complianceworkspace.Issue{
			Kind: "missing_qualification", Severity: "medium",
			Label: fmt.Sprintf("%d drivers missing qualification pieces", sum.Drivers.MissingQualification),
		})
	}
	if sum.Documents.ExpiringSoon > 0 {
		issues = append(issues, complianceworkspace.Issue{
			Kind: "docs_expiring", Severity: "medium",
			Label: fmt.Sprintf("%d documents expiring soon", sum.Documents.ExpiringSoon),
		})
	}
	if sum.Filings.Draft > 0 {
		issues = append(issues, complianceworkspace.Issue{
			Kind: "filings_draft", Severity: "low",
			Label: fmt.Sprintf("%d draft filings", sum.Filings.Draft),
		})
	}
	for _, v := range ready.Vehicles {
		if v.Status != complianceworkspace.ReadyStatusNotReady {
			continue
		}
		issues = append(issues, complianceworkspace.Issue{
			Kind: "inspection_not_ready", Severity: "high",
			EntityType: "vehicle", EntityID: v.VehicleID,
			Label:  v.Plate + " not inspection-ready",
			Detail: failDetail(v.Items),
		})
		if len(issues) >= 20 {
			break
		}
	}
	if len(issues) > 20 {
		issues = issues[:20]
	}
	return issues
}

func failDetail(items []complianceworkspace.ChecklistItem) string {
	parts := make([]string, 0)
	for _, it := range items {
		if !it.Pass && !it.Unknown {
			parts = append(parts, it.ID)
		}
	}
	return strings.Join(parts, ", ")
}
