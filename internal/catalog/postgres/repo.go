package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/notifications"
	"github.com/ostoul/ostoul-api/internal/platform/secrets"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type CatalogRepo struct {
	Pool    *pgxpool.Pool
	Secrets *secrets.Box
}

func (r *CatalogRepo) sealSecret(plaintext string) string {
	if r == nil || r.Secrets == nil {
		return plaintext
	}
	return r.Secrets.Encrypt(plaintext)
}

func (r *CatalogRepo) openSecret(stored string) string {
	if stored == "" {
		return ""
	}
	box := r.Secrets
	if box == nil {
		box = &secrets.Box{}
	}
	plain, err := box.Decrypt(stored)
	if err != nil {
		return ""
	}
	return plain
}

func (r *CatalogRepo) ListDrivers(ctx context.Context, tenantID string) ([]catalog.Driver, error) {
	return r.ListDriversWithFilter(ctx, tenantID, catalog.DriverListFilter{})
}

func (r *CatalogRepo) ListDriversFiltered(ctx context.Context, tenantID string, branchIDs *[]string, branchID string) ([]catalog.Driver, error) {
	return r.ListDriversWithFilter(ctx, tenantID, catalog.DriverListFilter{BranchIDs: branchIDs, BranchID: branchID})
}

const driverColumns = `id, tenant_id, name, status, vehicle_plate, phone, license,
	(SELECT ds.score FROM driver_score_daily ds
	  WHERE ds.tenant_id = drivers.tenant_id AND ds.driver_id = drivers.id
	    AND ds.score_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date),
	last_trip,
	license_class, license_number, license_expiry, hire_date, notes, photo_key, COALESCE(branch_id,''),
	COALESCE(employee_id,''), COALESCE(employment_status,'active'), COALESCE(email,''), deleted_at`

func scanDriver(scan func(dest ...any) error) (catalog.Driver, error) {
	var d catalog.Driver
	var safety *int
	err := scan(&d.ID, &d.TenantID, &d.Name, &d.Status, &d.VehiclePlate, &d.Phone, &d.License, &safety, &d.LastTrip,
		&d.LicenseClass, &d.LicenseNumber, &d.LicenseExpiry, &d.HireDate, &d.Notes, &d.PhotoKey, &d.BranchID,
		&d.EmployeeID, &d.EmploymentStatus, &d.Email, &d.DeletedAt)
	if err != nil {
		return catalog.Driver{}, err
	}
	d.Safety = safety
	if d.PhotoKey != "" {
		d.PhotoURL = "/api/v1/files/driver/" + d.ID + "/photo"
	}
	return d, nil
}

func (r *CatalogRepo) ListDriversWithFilter(ctx context.Context, tenantID string, f catalog.DriverListFilter) ([]catalog.Driver, error) {
	q := `
		SELECT ` + driverColumns + `
		FROM drivers WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if !f.IncludeDeleted {
		q += ` AND deleted_at IS NULL`
	}
	if f.BranchID != "" {
		q += fmt.Sprintf(` AND branch_id=$%d`, n)
		args = append(args, f.BranchID)
		n++
	} else if f.BranchIDs != nil {
		ids := *f.BranchIDs
		if len(ids) == 0 {
			q += ` AND (branch_id='' OR branch_id IS NULL)`
		} else {
			q += fmt.Sprintf(` AND (branch_id='' OR branch_id = ANY($%d))`, n)
			args = append(args, ids)
			n++
		}
	}
	q += ` ORDER BY name`
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.Driver
	for rows.Next() {
		d, err := scanDriver(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListAssets(ctx context.Context, tenantID string) ([]catalog.Asset, error) {
	return r.ListAssetsWithFilter(ctx, tenantID, catalog.AssetListFilter{})
}

const assetColumns = `id, tenant_id, name, type, plate, assigned_vehicle, site, status, serial, notes, photo_key, deleted_at`

func scanAsset(scan func(dest ...any) error) (catalog.Asset, error) {
	var a catalog.Asset
	err := scan(&a.ID, &a.TenantID, &a.Name, &a.Type, &a.Plate, &a.AssignedVehicle, &a.Site, &a.Status,
		&a.Serial, &a.Notes, &a.PhotoKey, &a.DeletedAt)
	if err != nil {
		return catalog.Asset{}, err
	}
	if a.PhotoKey != "" {
		a.PhotoURL = "/api/v1/files/asset/" + a.ID + "/photo"
	}
	return a, nil
}

func (r *CatalogRepo) ListAssetsWithFilter(ctx context.Context, tenantID string, f catalog.AssetListFilter) ([]catalog.Asset, error) {
	q := `
		SELECT ` + assetColumns + `
		FROM assets WHERE tenant_id=$1`
	args := []any{tenantID}
	if !f.IncludeDeleted {
		q += ` AND deleted_at IS NULL`
	}
	q += ` ORDER BY name`
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.Asset
	for rows.Next() {
		a, err := scanAsset(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListVehicleClasses(ctx context.Context, tenantID string) ([]catalog.VehicleClass, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, capacity, fuel_type, marker_color, vehicle_count
		FROM vehicle_classes WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.VehicleClass
	for rows.Next() {
		var c catalog.VehicleClass
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Name, &c.Capacity, &c.FuelType, &c.MarkerColor, &c.VehicleCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListVehicleGroups(ctx context.Context, tenantID string) ([]catalog.VehicleGroup, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, parent, manager, vehicle_count, region
		FROM vehicle_groups WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.VehicleGroup
	for rows.Next() {
		var g catalog.VehicleGroup
		if err := rows.Scan(&g.ID, &g.TenantID, &g.Name, &g.Parent, &g.Manager, &g.VehicleCount, &g.Region); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListCoPairs(ctx context.Context, tenantID string) ([]catalog.CoPair, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, primary_driver, co_driver, vehicle, effective_from, effective_to, status
		FROM co_driver_pairs WHERE tenant_id=$1 ORDER BY id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.CoPair
	for rows.Next() {
		var p catalog.CoPair
		if err := rows.Scan(&p.ID, &p.TenantID, &p.PrimaryDriver, &p.CoDriver, &p.Vehicle, &p.EffectiveFrom, &p.EffectiveTo, &p.Status); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListWorkOrders(ctx context.Context, tenantID string) ([]catalog.WorkOrder, error) {
	return r.ListWorkOrdersWithFilter(ctx, tenantID, catalog.WorkOrderListFilter{})
}

const workOrderColumns = `id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
	COALESCE(odometer_due,0), COALESCE(meter_interval_km,0),
	COALESCE(engine_hours_due,0), COALESCE(meter_interval_hours,0),
	COALESCE(blocks_dispatch,false), deleted_at`

func scanWorkOrder(scan func(dest ...any) error) (catalog.WorkOrder, error) {
	var w catalog.WorkOrder
	err := scan(&w.ID, &w.TenantID, &w.Vehicle, &w.Type, &w.Priority, &w.Due, &w.Assignee, &w.Status, &w.Cost,
		&w.OdometerDue, &w.MeterIntervalKm, &w.EngineHoursDue, &w.MeterIntervalHours, &w.BlocksDispatch, &w.DeletedAt)
	if err != nil {
		return catalog.WorkOrder{}, err
	}
	return w, nil
}

func (r *CatalogRepo) ListWorkOrdersWithFilter(ctx context.Context, tenantID string, f catalog.WorkOrderListFilter) ([]catalog.WorkOrder, error) {
	q := `
		SELECT ` + workOrderColumns + `
		FROM work_orders WHERE tenant_id=$1`
	args := []any{tenantID}
	if !f.IncludeDeleted {
		q += ` AND deleted_at IS NULL`
	}
	q += ` ORDER BY due`
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.WorkOrder
	for rows.Next() {
		w, err := scanWorkOrder(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListSites(ctx context.Context, tenantID string) ([]catalog.Site, error) {
	return r.ListSitesWithFilter(ctx, tenantID, catalog.SiteListFilter{})
}

func (r *CatalogRepo) ListSitesFiltered(ctx context.Context, tenantID string, branchIDs *[]string, branchID string) ([]catalog.Site, error) {
	return r.ListSitesWithFilter(ctx, tenantID, catalog.SiteListFilter{BranchIDs: branchIDs, BranchID: branchID})
}

const siteColumns = `id, tenant_id, name, type, address, city, contact, vehicles_present, hours, x, y, COALESCE(branch_id,''), deleted_at`

func scanSite(scan func(dest ...any) error) (catalog.Site, error) {
	var s catalog.Site
	err := scan(&s.ID, &s.TenantID, &s.Name, &s.Type, &s.Address, &s.City, &s.Contact, &s.VehiclesPresent, &s.Hours, &s.X, &s.Y, &s.BranchID, &s.DeletedAt)
	if err != nil {
		return catalog.Site{}, err
	}
	return s, nil
}

func (r *CatalogRepo) ListSitesWithFilter(ctx context.Context, tenantID string, f catalog.SiteListFilter) ([]catalog.Site, error) {
	q := `
		SELECT ` + siteColumns + `
		FROM sites WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if !f.IncludeDeleted {
		q += ` AND deleted_at IS NULL`
	}
	if f.BranchID != "" {
		q += fmt.Sprintf(` AND branch_id=$%d`, n)
		args = append(args, f.BranchID)
		n++
	} else if f.BranchIDs != nil {
		ids := *f.BranchIDs
		if len(ids) == 0 {
			q += ` AND (branch_id='' OR branch_id IS NULL)`
		} else {
			q += fmt.Sprintf(` AND (branch_id='' OR branch_id = ANY($%d))`, n)
			args = append(args, ids)
			n++
		}
	}
	q += ` ORDER BY name`
	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.Site
	for rows.Next() {
		s, err := scanSite(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListComplianceDocs(ctx context.Context, tenantID string) ([]catalog.ComplianceDoc, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, entity, entity_type, doc, expiry, status,
			entity_id, storage_key, mime_type, size_bytes, original_name
		FROM compliance_docs WHERE tenant_id=$1 ORDER BY expiry`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.ComplianceDoc
	for rows.Next() {
		var d catalog.ComplianceDoc
		if err := rows.Scan(&d.ID, &d.TenantID, &d.Entity, &d.EntityType, &d.Doc, &d.Expiry, &d.Status,
			&d.EntityID, &d.StorageKey, &d.MimeType, &d.SizeBytes, &d.OriginalName); err != nil {
			return nil, err
		}
		if d.StorageKey != "" {
			d.DownloadURL = "/api/v1/compliance/documents/" + d.ID + "/download"
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListIftaCrossings(ctx context.Context, tenantID string) ([]catalog.IftaCrossing, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, plate, from_juris, to_juris, date, odo
		FROM ifta_crossings WHERE tenant_id=$1 ORDER BY date DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.IftaCrossing
	for rows.Next() {
		var c catalog.IftaCrossing
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Plate, &c.FromJuris, &c.ToJuris, &c.Date, &c.Odo); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListWebhooks(ctx context.Context, tenantID string) ([]catalog.Webhook, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, endpoint, events, active, success_rate, last_delivery, deliveries
		FROM webhooks WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.Webhook
	for rows.Next() {
		var w catalog.Webhook
		if err := rows.Scan(&w.ID, &w.TenantID, &w.Name, &w.Endpoint, &w.Events, &w.Active, &w.SuccessRate, &w.LastDelivery, &w.Deliveries); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListDeviceModels(ctx context.Context, tenantID string) ([]catalog.DeviceModel, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, manufacturer, protocol, decoder, capabilities, firmware_compat,
			COALESCE(cap_can,false), COALESCE(cap_fuel_probe,false), COALESCE(cap_camera,false),
			COALESCE(cap_temp,false), COALESCE(cap_io,false), COALESCE(cap_backup_battery,false),
			COALESCE(cap_immobilize,false),
			COALESCE(certifications,''), COALESCE(protocol_notes,''), COALESCE(compatibility_rules::text,'{}')
		FROM device_models WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.DeviceModel
	for rows.Next() {
		var m catalog.DeviceModel
		if err := rows.Scan(
			&m.ID, &m.TenantID, &m.Name, &m.Manufacturer, &m.Protocol, &m.Decoder, &m.Capabilities, &m.FirmwareCompat,
			&m.CapCAN, &m.CapFuelProbe, &m.CapCamera, &m.CapTemp, &m.CapIO, &m.CapBackupBattery, &m.CapImmobilize,
			&m.Certifications, &m.ProtocolNotes, &m.CompatibilityRules,
		); err != nil {
			return nil, err
		}
		m.CompatibilityRules = normalizeCompatRules(m.CompatibilityRules)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) GetDeviceModel(ctx context.Context, tenantID, id string) (catalog.DeviceModel, error) {
	var m catalog.DeviceModel
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, manufacturer, protocol, decoder, capabilities, firmware_compat,
			COALESCE(cap_can,false), COALESCE(cap_fuel_probe,false), COALESCE(cap_camera,false),
			COALESCE(cap_temp,false), COALESCE(cap_io,false), COALESCE(cap_backup_battery,false),
			COALESCE(cap_immobilize,false),
			COALESCE(certifications,''), COALESCE(protocol_notes,''), COALESCE(compatibility_rules::text,'{}')
		FROM device_models WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(
		&m.ID, &m.TenantID, &m.Name, &m.Manufacturer, &m.Protocol, &m.Decoder, &m.Capabilities, &m.FirmwareCompat,
		&m.CapCAN, &m.CapFuelProbe, &m.CapCamera, &m.CapTemp, &m.CapIO, &m.CapBackupBattery, &m.CapImmobilize,
		&m.Certifications, &m.ProtocolNotes, &m.CompatibilityRules,
	)
	if err != nil {
		return catalog.DeviceModel{}, apperr.NotFound("device model")
	}
	m.CompatibilityRules = normalizeCompatRules(m.CompatibilityRules)
	return m, nil
}

func (r *CatalogRepo) ListFirmware(ctx context.Context, tenantID string) ([]catalog.FirmwareRelease, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, version, model, rollout, size, released, notes
		FROM firmware_releases WHERE tenant_id=$1 ORDER BY released DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.FirmwareRelease
	for rows.Next() {
		var f catalog.FirmwareRelease
		if err := rows.Scan(&f.ID, &f.TenantID, &f.Version, &f.Model, &f.Rollout, &f.Size, &f.Released, &f.Notes); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListOtaCampaigns(ctx context.Context, tenantID string) ([]catalog.OtaCampaign, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by
		FROM ota_campaigns WHERE tenant_id=$1 ORDER BY id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.OtaCampaign
	for rows.Next() {
		var c catalog.OtaCampaign
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Name, &c.Model, &c.Firmware, &c.Targets, &c.Progress, &c.Success, &c.Failed, &c.Status, &c.CreatedBy); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListOrgUsers(ctx context.Context, tenantID string) ([]catalog.OrgUser, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT ou.id, ou.tenant_id, COALESCE(ou.user_id, ''), ou.name, ou.email, ou.role, ou.status,
			EXISTS (
				SELECT 1 FROM user_mfa m
				WHERE m.user_id = ou.user_id AND m.enabled_at IS NOT NULL
			) AS mfa_enabled,
			ou.last_active
		FROM org_users ou WHERE ou.tenant_id=$1 ORDER BY ou.name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.OrgUser
	for rows.Next() {
		var u catalog.OrgUser
		if err := rows.Scan(&u.ID, &u.TenantID, &u.UserID, &u.Name, &u.Email, &u.Role, &u.Status, &u.MFAEnabled, &u.LastActive); err != nil {
			return nil, err
		}
		u.MFA = u.MFAEnabled
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) GetOrgUser(ctx context.Context, tenantID, id string) (catalog.OrgUser, error) {
	var u catalog.OrgUser
	err := r.Pool.QueryRow(ctx, `
		SELECT ou.id, ou.tenant_id, COALESCE(ou.user_id, ''), ou.name, ou.email, ou.role, ou.status,
			EXISTS (
				SELECT 1 FROM user_mfa m
				WHERE m.user_id = ou.user_id AND m.enabled_at IS NOT NULL
			) AS mfa_enabled,
			ou.last_active
		FROM org_users ou WHERE ou.id=$1 AND ou.tenant_id=$2`, id, tenantID).
		Scan(&u.ID, &u.TenantID, &u.UserID, &u.Name, &u.Email, &u.Role, &u.Status, &u.MFAEnabled, &u.LastActive)
	if err != nil {
		return catalog.OrgUser{}, apperr.NotFound("user")
	}
	u.MFA = u.MFAEnabled
	return u, nil
}

func (r *CatalogRepo) ListApiKeys(ctx context.Context, tenantID string) ([]catalog.ApiKey, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, prefix, scopes, created, last_used, status
		FROM api_keys WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.ApiKey
	for rows.Next() {
		var k catalog.ApiKey
		if err := rows.Scan(&k.ID, &k.TenantID, &k.Name, &k.Prefix, &k.Scopes, &k.Created, &k.LastUsed, &k.Status); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListAudit(ctx context.Context, tenantID string) ([]catalog.AuditEntry, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, actor, action, entity, time, ip
		FROM audit_entries WHERE tenant_id=$1
		ORDER BY occurred_at DESC NULLS LAST, time DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.AuditEntry
	for rows.Next() {
		var a catalog.AuditEntry
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Actor, &a.Action, &a.Entity, &a.Time, &a.IP); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListAuditByActions(ctx context.Context, tenantID string, actions []string, limit int) ([]catalog.AuditEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	if len(actions) == 0 {
		return []catalog.AuditEntry{}, nil
	}
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, actor, action, entity, time, ip
		FROM audit_entries
		WHERE tenant_id = $1 AND action = ANY($2)
		ORDER BY occurred_at DESC NULLS LAST, time DESC
		LIMIT $3`, tenantID, actions, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.AuditEntry
	for rows.Next() {
		var a catalog.AuditEntry
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Actor, &a.Action, &a.Entity, &a.Time, &a.IP); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListImportAudit(ctx context.Context, tenantID string, limit int) ([]catalog.AuditEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, actor, action, entity, time, ip
		FROM audit_entries
		WHERE tenant_id = $1
		  AND (action = 'job.import' OR action LIKE 'onboarding.import.%')
		ORDER BY occurred_at DESC NULLS LAST, time DESC
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.AuditEntry
	for rows.Next() {
		var a catalog.AuditEntry
		if err := rows.Scan(&a.ID, &a.TenantID, &a.Actor, &a.Action, &a.Entity, &a.Time, &a.IP); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) InsertAudit(ctx context.Context, e catalog.AuditEntry) (catalog.AuditEntry, error) {
	if e.ID == "" {
		e.ID = ids.New("aud")
	}
	now := time.Now().UTC()
	if e.Time == "" {
		e.Time = now.Format(time.RFC3339)
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO audit_entries (id, tenant_id, actor, action, entity, time, ip, occurred_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		e.ID, e.TenantID, e.Actor, e.Action, e.Entity, e.Time, e.IP, now)
	return e, err
}

func (r *CatalogRepo) ListFeatureFlags(ctx context.Context, tenantID string) ([]catalog.FeatureFlag, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, env, enabled, rollout_pct, owner, updated
		FROM feature_flags WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.FeatureFlag
	for rows.Next() {
		var f catalog.FeatureFlag
		if err := rows.Scan(&f.ID, &f.TenantID, &f.Name, &f.Env, &f.Enabled, &f.RolloutPct, &f.Owner, &f.Updated); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListGdprRequests(ctx context.Context, tenantID string) ([]catalog.GdprRequest, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, type, subject, status, requested, due,
		       COALESCE(error,''), COALESCE(result_summary,''), processed_at,
		       COALESCE(artifact_key,''), COALESCE(artifact_file_name,'')
		FROM gdpr_requests WHERE tenant_id=$1 ORDER BY due`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.GdprRequest
	for rows.Next() {
		var g catalog.GdprRequest
		var processed *time.Time
		var artifactKey string
		if err := rows.Scan(&g.ID, &g.TenantID, &g.Type, &g.Subject, &g.Status, &g.Requested, &g.Due, &g.Error, &g.ResultSummary, &processed, &artifactKey, &g.ArtifactFileName); err != nil {
			return nil, err
		}
		if processed != nil {
			g.ProcessedAt = processed.UTC().Format(time.RFC3339)
		}
		if artifactKey != "" && strings.EqualFold(g.Status, "completed") {
			g.DownloadURL = "/api/v1/gdpr/requests/" + g.ID + "/download"
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListSsoConnections(ctx context.Context, tenantID string) ([]catalog.SsoConnection, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, protocol, status, domain, last_sync,
		       COALESCE(metadata_url,''), COALESCE(scim_base_url,''),
		       COALESCE(client_id,''), COALESCE(redirect_uri,''),
		       COALESCE(default_role,'Viewer'),
		       (COALESCE(scim_token_hash,'') <> '')
		FROM sso_connections WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.SsoConnection
	for rows.Next() {
		var s catalog.SsoConnection
		if err := rows.Scan(&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Status, &s.Domain, &s.LastSync,
			&s.MetadataURL, &s.ScimBaseURL, &s.ClientID, &s.RedirectURI, &s.DefaultRole, &s.ScimTokenConfigured); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *CatalogRepo) ListAlertRules(ctx context.Context, tenantID string) ([]catalog.AlertRule, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, name, rule_type, threshold, active
		FROM alert_rules WHERE tenant_id=$1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.AlertRule
	for rows.Next() {
		var rule catalog.AlertRule
		if err := rows.Scan(&rule.ID, &rule.TenantID, &rule.Name, &rule.RuleType, &rule.Threshold, &rule.Active); err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	return out, rows.Err()
}

// CatalogService implements catalog.Service.
type CatalogService struct {
	Repo *CatalogRepo
	// SMS delivers driver messages when channel=sms (nil → failed status).
	SMS notifications.SMSSender
	// Commands pushes OTA firmware via Traccar (nil → devices marked failed on push).
	Commands devices.CommandPort
	// Bus publishes alert.rules_changed so workers drop stale rules caches (optional).
	Bus eventbus.Bus
}

func (s *CatalogService) ListDrivers(ctx context.Context, tenantID string) ([]catalog.Driver, error) {
	return s.Repo.ListDrivers(ctx, tenantID)
}
func (s *CatalogService) ListDriversFiltered(ctx context.Context, tenantID string, branchIDs *[]string, branchID string) ([]catalog.Driver, error) {
	return s.Repo.ListDriversFiltered(ctx, tenantID, branchIDs, branchID)
}
func (s *CatalogService) ListDriversWithFilter(ctx context.Context, tenantID string, f catalog.DriverListFilter) ([]catalog.Driver, error) {
	return s.Repo.ListDriversWithFilter(ctx, tenantID, f)
}
func (s *CatalogService) ListAssets(ctx context.Context, tenantID string) ([]catalog.Asset, error) {
	return s.Repo.ListAssets(ctx, tenantID)
}
func (s *CatalogService) ListAssetsWithFilter(ctx context.Context, tenantID string, f catalog.AssetListFilter) ([]catalog.Asset, error) {
	return s.Repo.ListAssetsWithFilter(ctx, tenantID, f)
}
func (s *CatalogService) ListVehicleClasses(ctx context.Context, tenantID string) ([]catalog.VehicleClass, error) {
	return s.Repo.ListVehicleClasses(ctx, tenantID)
}
func (s *CatalogService) ListVehicleGroups(ctx context.Context, tenantID string) ([]catalog.VehicleGroup, error) {
	return s.Repo.ListVehicleGroups(ctx, tenantID)
}
func (s *CatalogService) ListCoPairs(ctx context.Context, tenantID string) ([]catalog.CoPair, error) {
	return s.Repo.ListCoPairs(ctx, tenantID)
}
func (s *CatalogService) ListWorkOrders(ctx context.Context, tenantID string) ([]catalog.WorkOrder, error) {
	return s.Repo.ListWorkOrders(ctx, tenantID)
}
func (s *CatalogService) ListWorkOrdersWithFilter(ctx context.Context, tenantID string, f catalog.WorkOrderListFilter) ([]catalog.WorkOrder, error) {
	return s.Repo.ListWorkOrdersWithFilter(ctx, tenantID, f)
}
func (s *CatalogService) ListSites(ctx context.Context, tenantID string) ([]catalog.Site, error) {
	return s.Repo.ListSites(ctx, tenantID)
}
func (s *CatalogService) ListSitesFiltered(ctx context.Context, tenantID string, branchIDs *[]string, branchID string) ([]catalog.Site, error) {
	return s.Repo.ListSitesFiltered(ctx, tenantID, branchIDs, branchID)
}
func (s *CatalogService) ListSitesWithFilter(ctx context.Context, tenantID string, f catalog.SiteListFilter) ([]catalog.Site, error) {
	return s.Repo.ListSitesWithFilter(ctx, tenantID, f)
}
func (s *CatalogService) ListComplianceDocs(ctx context.Context, tenantID string) ([]catalog.ComplianceDoc, error) {
	return s.Repo.ListComplianceDocs(ctx, tenantID)
}
func (s *CatalogService) ListIftaCrossings(ctx context.Context, tenantID string) ([]catalog.IftaCrossing, error) {
	return s.Repo.ListIftaCrossings(ctx, tenantID)
}
func (s *CatalogService) ListWebhooks(ctx context.Context, tenantID string) ([]catalog.Webhook, error) {
	return s.Repo.ListWebhooks(ctx, tenantID)
}
func (s *CatalogService) ListDeviceModels(ctx context.Context, tenantID string) ([]catalog.DeviceModel, error) {
	return s.Repo.ListDeviceModels(ctx, tenantID)
}
func (s *CatalogService) ListFirmware(ctx context.Context, tenantID string) ([]catalog.FirmwareRelease, error) {
	return s.Repo.ListFirmware(ctx, tenantID)
}
func (s *CatalogService) ListOtaCampaigns(ctx context.Context, tenantID string) ([]catalog.OtaCampaign, error) {
	return s.Repo.ListOtaCampaigns(ctx, tenantID)
}
func (s *CatalogService) ListOrgUsers(ctx context.Context, tenantID string) ([]catalog.OrgUser, error) {
	return s.Repo.ListOrgUsers(ctx, tenantID)
}
func (s *CatalogService) ListApiKeys(ctx context.Context, tenantID string) ([]catalog.ApiKey, error) {
	return s.Repo.ListApiKeys(ctx, tenantID)
}
func (s *CatalogService) ListAudit(ctx context.Context, tenantID string) ([]catalog.AuditEntry, error) {
	return s.Repo.ListAudit(ctx, tenantID)
}

func (s *CatalogService) ListAuditByActions(ctx context.Context, tenantID string, actions []string, limit int) ([]catalog.AuditEntry, error) {
	return s.Repo.ListAuditByActions(ctx, tenantID, actions, limit)
}

func (s *CatalogService) ListImportAudit(ctx context.Context, tenantID string, limit int) ([]catalog.AuditEntry, error) {
	return s.Repo.ListImportAudit(ctx, tenantID, limit)
}
func (s *CatalogService) InsertAudit(ctx context.Context, tenantID string, e catalog.AuditEntry) (catalog.AuditEntry, error) {
	e.TenantID = tenantID
	return s.Repo.InsertAudit(ctx, e)
}
func (s *CatalogService) ListFeatureFlags(ctx context.Context, tenantID string) ([]catalog.FeatureFlag, error) {
	return s.Repo.ListFeatureFlags(ctx, tenantID)
}
func (s *CatalogService) ListGdprRequests(ctx context.Context, tenantID string) ([]catalog.GdprRequest, error) {
	return s.Repo.ListGdprRequests(ctx, tenantID)
}
func (s *CatalogService) ListSsoConnections(ctx context.Context, tenantID string) ([]catalog.SsoConnection, error) {
	return s.Repo.ListSsoConnections(ctx, tenantID)
}
