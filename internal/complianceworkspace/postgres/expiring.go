package postgres

import (
	"context"
	"sort"
	"time"

	"github.com/ostoul/ostoul-api/internal/complianceworkspace"
)

func (s *Service) Expiring(ctx context.Context, tenantID string, opts complianceworkspace.ExpiringOpts) (complianceworkspace.ExpiringRollup, error) {
	now := time.Now().UTC()
	days := opts.Days
	if days < 1 {
		days = s.windowDays(ctx, tenantID)
	}
	if days > 365 {
		days = 365
	}
	today := now.Format("2006-01-02")
	soon := now.AddDate(0, 0, days).Format("2006-01-02")

	out := complianceworkspace.ExpiringRollup{
		Days:     days,
		AsOf:     now,
		Branches: make([]complianceworkspace.BranchExpiring, 0),
	}

	branchNames := map[string]string{complianceworkspace.BranchUnassigned: "Unassigned"}
	brRows, err := s.Pool.Query(ctx, `SELECT id, name FROM branches WHERE tenant_id=$1`, tenantID)
	if err != nil {
		return out, err
	}
	for brRows.Next() {
		var id, name string
		if err := brRows.Scan(&id, &name); err != nil {
			brRows.Close()
			return out, err
		}
		branchNames[id] = name
	}
	brRows.Close()

	items := make([]complianceworkspace.ExpiringItem, 0)

	cdRows, err := s.Pool.Query(ctx, `
		SELECT c.id, c.entity_type, COALESCE(NULLIF(c.entity_id,''), c.entity), c.entity, c.doc, c.expiry,
		       COALESCE(NULLIF(v.branch_id,''), $3)
		FROM compliance_docs c
		LEFT JOIN vehicles v ON v.tenant_id=c.tenant_id AND v.deleted_at IS NULL
		  AND (v.id=c.entity_id OR v.plate=c.entity)
		WHERE c.tenant_id=$1 AND c.expiry <> '' AND c.expiry <= $2
		  AND c.entity_type IN ('vehicle','asset')`,
		tenantID, soon, complianceworkspace.BranchUnassigned)
	if err != nil {
		return out, err
	}
	for cdRows.Next() {
		var it complianceworkspace.ExpiringItem
		if err := cdRows.Scan(&it.ID, &it.EntityType, &it.EntityID, &it.EntityLabel, &it.Label, &it.Expiry, &it.BranchID); err != nil {
			cdRows.Close()
			return out, err
		}
		it.Source = complianceworkspace.SourceComplianceDoc
		it.Status = complianceworkspace.ExpiryStatus(it.Expiry, today, soon)
		if it.Status == "" || it.Status == "valid" {
			continue
		}
		items = append(items, it)
	}
	cdRows.Close()

	cdDrv, err := s.Pool.Query(ctx, `
		SELECT c.id, COALESCE(NULLIF(c.entity_id,''), c.entity), COALESCE(d.name, c.entity), c.doc, c.expiry,
		       COALESCE(NULLIF(d.branch_id,''), $3)
		FROM compliance_docs c
		LEFT JOIN drivers d ON d.tenant_id=c.tenant_id AND d.deleted_at IS NULL
		  AND (d.id=c.entity_id OR d.id=c.entity OR d.name=c.entity)
		WHERE c.tenant_id=$1 AND c.expiry <> '' AND c.expiry <= $2
		  AND c.entity_type='driver'`,
		tenantID, soon, complianceworkspace.BranchUnassigned)
	if err != nil {
		return out, err
	}
	for cdDrv.Next() {
		var it complianceworkspace.ExpiringItem
		it.EntityType = "driver"
		it.Source = complianceworkspace.SourceComplianceDoc
		if err := cdDrv.Scan(&it.ID, &it.EntityID, &it.EntityLabel, &it.Label, &it.Expiry, &it.BranchID); err != nil {
			cdDrv.Close()
			return out, err
		}
		it.Status = complianceworkspace.ExpiryStatus(it.Expiry, today, soon)
		if it.Status == "" || it.Status == "valid" {
			continue
		}
		items = append(items, it)
	}
	cdDrv.Close()

	docRows, err := s.Pool.Query(ctx, `
		SELECT d.id, d.driver_id, dr.name, COALESCE(NULLIF(d.label,''), d.kind), d.expiry,
		       COALESCE(NULLIF(dr.branch_id,''), $3)
		FROM driver_documents d
		JOIN drivers dr ON dr.id=d.driver_id AND dr.tenant_id=d.tenant_id
		WHERE d.tenant_id=$1 AND d.expiry <> '' AND d.expiry <= $2
		  AND dr.deleted_at IS NULL`,
		tenantID, soon, complianceworkspace.BranchUnassigned)
	if err != nil {
		return out, err
	}
	for docRows.Next() {
		var it complianceworkspace.ExpiringItem
		it.Source = complianceworkspace.SourceDriverDocument
		it.EntityType = "driver"
		if err := docRows.Scan(&it.ID, &it.EntityID, &it.EntityLabel, &it.Label, &it.Expiry, &it.BranchID); err != nil {
			docRows.Close()
			return out, err
		}
		it.Status = complianceworkspace.ExpiryStatus(it.Expiry, today, soon)
		if it.Status == "" || it.Status == "valid" {
			continue
		}
		items = append(items, it)
	}
	docRows.Close()

	licRows, err := s.Pool.Query(ctx, `
		SELECT id, name, license_expiry, COALESCE(NULLIF(branch_id,''), $3)
		FROM drivers
		WHERE tenant_id=$1 AND deleted_at IS NULL
		  AND license_expiry <> '' AND license_expiry <= $2
		  AND employment_status NOT IN ('terminated')`,
		tenantID, soon, complianceworkspace.BranchUnassigned)
	if err != nil {
		return out, err
	}
	for licRows.Next() {
		var it complianceworkspace.ExpiringItem
		it.Source = complianceworkspace.SourceLicence
		it.EntityType = "driver"
		it.Label = "Licence"
		if err := licRows.Scan(&it.EntityID, &it.EntityLabel, &it.Expiry, &it.BranchID); err != nil {
			licRows.Close()
			return out, err
		}
		it.ID = "licence:" + it.EntityID
		it.Status = complianceworkspace.ExpiryStatus(it.Expiry, today, soon)
		if it.Status == "" || it.Status == "valid" {
			continue
		}
		items = append(items, it)
	}
	licRows.Close()

	trnRows, err := s.Pool.Query(ctx, `
		SELECT t.id, t.driver_id, dr.name, t.course_name, t.expires_at,
		       COALESCE(NULLIF(dr.branch_id,''), $3)
		FROM driver_training t
		JOIN drivers dr ON dr.id=t.driver_id AND dr.tenant_id=t.tenant_id
		WHERE t.tenant_id=$1 AND t.expires_at <> '' AND t.expires_at <= $2
		  AND dr.deleted_at IS NULL`,
		tenantID, soon, complianceworkspace.BranchUnassigned)
	if err != nil {
		return out, err
	}
	for trnRows.Next() {
		var it complianceworkspace.ExpiringItem
		it.Source = complianceworkspace.SourceTraining
		it.EntityType = "driver"
		if err := trnRows.Scan(&it.ID, &it.EntityID, &it.EntityLabel, &it.Label, &it.Expiry, &it.BranchID); err != nil {
			trnRows.Close()
			return out, err
		}
		it.Status = complianceworkspace.ExpiryStatus(it.Expiry, today, soon)
		if it.Status == "" || it.Status == "valid" {
			continue
		}
		items = append(items, it)
	}
	trnRows.Close()

	if opts.BranchID != "" {
		filtered := items[:0]
		for _, it := range items {
			if it.BranchID == opts.BranchID {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}

	byBranch := map[string]*complianceworkspace.BranchExpiring{}
	for _, it := range items {
		bid := it.BranchID
		if bid == "" {
			bid = complianceworkspace.BranchUnassigned
			it.BranchID = bid
		}
		b, ok := byBranch[bid]
		if !ok {
			name := branchNames[bid]
			if name == "" {
				name = bid
			}
			b = &complianceworkspace.BranchExpiring{
				BranchID:   bid,
				BranchName: name,
				Items:      make([]complianceworkspace.ExpiringItem, 0),
			}
			byBranch[bid] = b
		}
		if it.Status == complianceworkspace.StatusExpired {
			b.Expired++
		} else {
			b.ExpiringSoon++
		}
		b.Items = append(b.Items, it)
	}

	for _, b := range byBranch {
		sort.Slice(b.Items, func(i, j int) bool {
			if b.Items[i].Expiry == b.Items[j].Expiry {
				return b.Items[i].Label < b.Items[j].Label
			}
			return b.Items[i].Expiry < b.Items[j].Expiry
		})
		out.Branches = append(out.Branches, *b)
	}
	sort.Slice(out.Branches, func(i, j int) bool {
		if out.Branches[i].BranchID == complianceworkspace.BranchUnassigned {
			return false
		}
		if out.Branches[j].BranchID == complianceworkspace.BranchUnassigned {
			return true
		}
		return out.Branches[i].BranchName < out.Branches[j].BranchName
	})
	return out, nil
}
