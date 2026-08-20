package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/complianceworkspace"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (s *Service) QualificationFile(ctx context.Context, tenantID, driverID string) (complianceworkspace.QualificationFile, error) {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	days := s.windowDays(ctx, tenantID)
	soon := now.AddDate(0, 0, days).Format("2006-01-02")

	var out complianceworkspace.QualificationFile
	out.AsOf = now
	out.Documents = make([]complianceworkspace.QualificationDocument, 0)
	out.Training = make([]complianceworkspace.QualificationTraining, 0)
	out.Incidents = make([]complianceworkspace.QualificationIncident, 0)

	err := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, status, COALESCE(employment_status,''), COALESCE(employee_id,''),
		       COALESCE(email,''), COALESCE(phone,''), COALESCE(branch_id,''),
		       COALESCE(license_class,''), COALESCE(license_number,''), COALESCE(license_expiry,'')
		FROM drivers
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, driverID, tenantID).
		Scan(&out.DriverID, &out.TenantID, &out.Name, &out.Status, &out.EmploymentStatus, &out.EmployeeID,
			&out.Email, &out.Phone, &out.BranchID,
			&out.Licence.Class, &out.Licence.Number, &out.Licence.Expiry)
	if err != nil {
		if err == pgx.ErrNoRows {
			return out, apperr.NotFound("driver")
		}
		return out, err
	}
	if out.BranchID != "" {
		_ = s.Pool.QueryRow(ctx, `SELECT name FROM branches WHERE id=$1 AND tenant_id=$2`, out.BranchID, tenantID).
			Scan(&out.BranchName)
	}

	if out.Licence.Expiry == "" {
		out.Licence.Status = "missing"
	} else {
		st := complianceworkspace.ExpiryStatus(out.Licence.Expiry, today, soon)
		if st == "" {
			st = "valid"
		}
		out.Licence.Status = st
	}

	docRows, err := s.Pool.Query(ctx, `
		SELECT id, kind, label, expiry, original_name, created_at
		FROM driver_documents WHERE tenant_id=$1 AND driver_id=$2 ORDER BY created_at DESC`,
		tenantID, driverID)
	if err != nil {
		return out, err
	}
	for docRows.Next() {
		var d complianceworkspace.QualificationDocument
		if err := docRows.Scan(&d.ID, &d.Kind, &d.Label, &d.Expiry, &d.OriginalName, &d.CreatedAt); err != nil {
			docRows.Close()
			return out, err
		}
		d.DownloadURL = "/api/v1/drivers/" + driverID + "/documents/" + d.ID + "/download"
		if d.Expiry != "" {
			d.Status = complianceworkspace.ExpiryStatus(d.Expiry, today, soon)
			if d.Status == "" {
				d.Status = "valid"
			}
		}
		out.Documents = append(out.Documents, d)
	}
	docRows.Close()

	trnRows, err := s.Pool.Query(ctx, `
		SELECT id, course_name, provider, completed_at, expires_at, notes
		FROM driver_training WHERE tenant_id=$1 AND driver_id=$2 ORDER BY created_at DESC`,
		tenantID, driverID)
	if err != nil {
		return out, err
	}
	for trnRows.Next() {
		var t complianceworkspace.QualificationTraining
		if err := trnRows.Scan(&t.ID, &t.CourseName, &t.Provider, &t.CompletedAt, &t.ExpiresAt, &t.Notes); err != nil {
			trnRows.Close()
			return out, err
		}
		if t.ExpiresAt != "" {
			t.Status = complianceworkspace.ExpiryStatus(t.ExpiresAt, today, soon)
			if t.Status == "" {
				t.Status = "valid"
			}
		}
		out.Training = append(out.Training, t)
	}
	trnRows.Close()

	incRows, err := s.Pool.Query(ctx, `
		SELECT id, occurred_at, severity, category, description, status
		FROM driver_incidents WHERE tenant_id=$1 AND driver_id=$2 ORDER BY created_at DESC`,
		tenantID, driverID)
	if err != nil {
		return out, err
	}
	openInc := 0
	for incRows.Next() {
		var inc complianceworkspace.QualificationIncident
		if err := incRows.Scan(&inc.ID, &inc.OccurredAt, &inc.Severity, &inc.Category, &inc.Description, &inc.Status); err != nil {
			incRows.Close()
			return out, err
		}
		if inc.Status == "open" {
			openInc++
		}
		out.Incidents = append(out.Incidents, inc)
	}
	incRows.Close()

	licenceExpired := out.Licence.Status == complianceworkspace.StatusExpired || out.Licence.Status == "missing"
	out.Completeness = complianceworkspace.CompletenessScore(
		out.Licence.Expiry != "", licenceExpired,
		len(out.Documents), len(out.Training), openInc,
	)
	return out, nil
}
