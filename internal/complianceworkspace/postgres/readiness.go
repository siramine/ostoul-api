package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/complianceworkspace"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (s *Service) InspectionReadiness(ctx context.Context, tenantID string, opts complianceworkspace.InspectionOpts) (complianceworkspace.InspectionReadiness, error) {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	out := complianceworkspace.InspectionReadiness{
		AsOf:     now,
		Vehicles: make([]complianceworkspace.VehicleReadiness, 0),
	}

	type docType struct {
		ID   string
		Name string
	}
	required := make([]docType, 0)
	dtRows, err := s.Pool.Query(ctx, `
		SELECT id, name FROM compliance_doc_types
		WHERE tenant_id=$1 AND required=true AND entity_type='vehicle'
		ORDER BY name`, tenantID)
	if err != nil {
		return out, err
	}
	for dtRows.Next() {
		var d docType
		if err := dtRows.Scan(&d.ID, &d.Name); err != nil {
			dtRows.Close()
			return out, err
		}
		required = append(required, d)
	}
	dtRows.Close()

	q := `
		SELECT id, plate, COALESCE(branch_id,''), COALESCE(driver_id,'')
		FROM vehicles
		WHERE tenant_id=$1 AND deleted_at IS NULL`
	args := []any{tenantID}
	if opts.VehicleID != "" {
		q += ` AND id=$2`
		args = append(args, opts.VehicleID)
	}
	q += ` ORDER BY plate LIMIT 500`

	vRows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return out, err
	}
	defer vRows.Close()

	for vRows.Next() {
		var vr complianceworkspace.VehicleReadiness
		var driverID string
		if err := vRows.Scan(&vr.VehicleID, &vr.Plate, &vr.BranchID, &driverID); err != nil {
			return out, err
		}
		vr.Items = make([]complianceworkspace.ChecklistItem, 0, 4)

		reqItem := complianceworkspace.ChecklistItem{ID: complianceworkspace.CheckRequiredDocs}
		verItem := complianceworkspace.ChecklistItem{ID: complianceworkspace.CheckDocsVerified}
		if len(required) == 0 {
			reqItem.Pass = true
			reqItem.Unknown = true
			reqItem.Detail = "no required vehicle doc types configured"
			verItem.Pass = true
			verItem.Unknown = true
			verItem.Detail = "no required vehicle doc types configured"
		} else {
			missing := make([]string, 0)
			unverified := make([]string, 0)
			for _, dt := range required {
				var docID, verStatus, expiry string
				err := s.Pool.QueryRow(ctx, `
					SELECT id, COALESCE(verification_status,''), COALESCE(expiry,'')
					FROM compliance_docs
					WHERE tenant_id=$1 AND entity_type='vehicle'
					  AND (entity_id=$2 OR entity=$3)
					  AND (doc_type_id=$4 OR lower(doc)=lower($5))
					  AND status NOT IN ('missing')
					ORDER BY CASE WHEN verification_status='verified' THEN 0 ELSE 1 END, expiry DESC
					LIMIT 1`,
					tenantID, vr.VehicleID, vr.Plate, dt.ID, dt.Name).
					Scan(&docID, &verStatus, &expiry)
				if err != nil {
					missing = append(missing, dt.Name)
					continue
				}
				if expiry != "" && expiry < today {
					missing = append(missing, dt.Name+" (expired)")
					continue
				}
				if verStatus != "verified" {
					unverified = append(unverified, dt.Name)
				}
			}
			reqItem.Pass = len(missing) == 0
			if !reqItem.Pass {
				reqItem.Detail = "missing: " + strings.Join(missing, ", ")
			}
			verItem.Pass = reqItem.Pass && len(unverified) == 0
			if reqItem.Pass && len(unverified) > 0 {
				verItem.Detail = "unverified: " + strings.Join(unverified, ", ")
			} else if !reqItem.Pass {
				verItem.Pass = false
				verItem.Detail = "required docs incomplete"
			}
		}
		vr.Items = append(vr.Items, reqItem, verItem)

		oosItem := complianceworkspace.ChecklistItem{ID: complianceworkspace.CheckNoOOSDVIR, Pass: true}
		var oosID string
		_ = s.Pool.QueryRow(ctx, `
			SELECT id FROM dvir_submissions
			WHERE tenant_id=$1 AND vehicle_id=$2 AND blocks_dispatch=true
			  AND submitted_at > now() - interval '24 hours'
			ORDER BY submitted_at DESC LIMIT 1`, tenantID, vr.VehicleID).Scan(&oosID)
		if oosID != "" {
			oosItem.Pass = false
			oosItem.Detail = "oos dvir " + oosID
		}
		vr.Items = append(vr.Items, oosItem)

		licItem := complianceworkspace.ChecklistItem{ID: complianceworkspace.CheckDriverLicence}
		if driverID == "" {
			licItem.Pass = true
			licItem.Unknown = true
			licItem.Detail = "no assigned driver"
		} else {
			var expiry string
			err := s.Pool.QueryRow(ctx, `
				SELECT COALESCE(license_expiry,'')
				FROM drivers WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
				driverID, tenantID).Scan(&expiry)
			if err != nil {
				licItem.Pass = false
				licItem.Detail = "assigned driver not found"
			} else if expiry == "" {
				licItem.Pass = false
				licItem.Detail = "licence expiry missing"
			} else if expiry < today {
				licItem.Pass = false
				licItem.Detail = "licence expired " + expiry
			} else {
				licItem.Pass = true
			}
		}
		vr.Items = append(vr.Items, licItem)

		vr.Status = vehicleStatus(vr.Items)
		switch vr.Status {
		case complianceworkspace.ReadyStatusReady:
			out.Summary.Ready++
		case complianceworkspace.ReadyStatusNotReady:
			out.Summary.NotReady++
		default:
			out.Summary.Unknown++
		}
		out.Vehicles = append(out.Vehicles, vr)
	}
	if err := vRows.Err(); err != nil {
		return out, err
	}
	if opts.VehicleID != "" && len(out.Vehicles) == 0 {
		return out, apperr.NotFound("vehicle")
	}
	return out, nil
}

func vehicleStatus(items []complianceworkspace.ChecklistItem) string {
	anyFail := false
	anyConcretePass := false
	for _, it := range items {
		if !it.Pass && !it.Unknown {
			anyFail = true
		}
		if it.Pass && !it.Unknown {
			anyConcretePass = true
		}
	}
	if anyFail {
		return complianceworkspace.ReadyStatusNotReady
	}
	if anyConcretePass {
		return complianceworkspace.ReadyStatusReady
	}
	return complianceworkspace.ReadyStatusUnknown
}
