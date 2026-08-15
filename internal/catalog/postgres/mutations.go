package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

func (r *CatalogRepo) CreateDriver(ctx context.Context, d catalog.Driver) (catalog.Driver, error) {
	if d.ID == "" {
		d.ID = ids.New("drv")
	}
	if d.Status == "" {
		d.Status = "off-duty"
	}
	if d.License == "" {
		d.License = "valid"
	}
	if d.EmploymentStatus == "" {
		d.EmploymentStatus = "active"
	}
	// IPC W4: never accept client-supplied safety scores; worker mirrors real daily scores.
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO drivers (id, tenant_id, name, status, vehicle_plate, phone, license, safety, last_trip,
			license_class, license_number, license_expiry, hire_date, notes, photo_key, branch_id,
			employee_id, employment_status, email)
		VALUES ($1,$2,$3,$4,$5,$6,$7,0,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		d.ID, d.TenantID, d.Name, d.Status, d.VehiclePlate, d.Phone, d.License, d.LastTrip,
		d.LicenseClass, d.LicenseNumber, d.LicenseExpiry, d.HireDate, d.Notes, d.PhotoKey, d.BranchID,
		d.EmployeeID, d.EmploymentStatus, d.Email)
	if err != nil {
		return catalog.Driver{}, err
	}
	d.Safety = nil
	if d.PhotoKey != "" {
		d.PhotoURL = "/api/v1/files/driver/" + d.ID + "/photo"
	}
	return d, nil
}

func (r *CatalogRepo) GetDriver(ctx context.Context, tenantID, id string) (catalog.Driver, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+driverColumns+`
		FROM drivers WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	d, err := scanDriver(row.Scan)
	if err != nil {
		return catalog.Driver{}, apperr.NotFound("driver")
	}
	return d, nil
}

func (r *CatalogRepo) UpdateDriver(ctx context.Context, d catalog.Driver) (catalog.Driver, error) {
	if d.EmploymentStatus == "" {
		d.EmploymentStatus = "active"
	}
	// Do not overwrite drivers.safety from client — scoring worker is source of truth (IPC W4).
	tag, err := r.Pool.Exec(ctx, `
		UPDATE drivers SET name=$3, status=$4, vehicle_plate=$5, phone=$6, license=$7, last_trip=$8,
			license_class=$9, license_number=$10, license_expiry=$11, hire_date=$12, notes=$13, photo_key=$14, branch_id=$15,
			employee_id=$16, employment_status=$17, email=$18
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		d.ID, d.TenantID, d.Name, d.Status, d.VehiclePlate, d.Phone, d.License, d.LastTrip,
		d.LicenseClass, d.LicenseNumber, d.LicenseExpiry, d.HireDate, d.Notes, d.PhotoKey, d.BranchID,
		d.EmployeeID, d.EmploymentStatus, d.Email)
	if err != nil {
		return catalog.Driver{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.Driver{}, apperr.NotFound("driver")
	}
	return r.GetDriver(ctx, d.TenantID, d.ID)
}

func (r *CatalogRepo) SoftDeleteDriver(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE drivers SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("driver")
	}
	return nil
}

func (r *CatalogRepo) RestoreDriver(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE drivers SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("driver")
	}
	return nil
}

func (r *CatalogRepo) SetDriverPhotoKey(ctx context.Context, tenantID, id, photoKey string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE drivers SET photo_key=$3 WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID, photoKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("driver")
	}
	return nil
}

func (r *CatalogRepo) CreateAsset(ctx context.Context, a catalog.Asset) (catalog.Asset, error) {
	if a.ID == "" {
		a.ID = ids.New("ast")
	}
	if a.Status == "" {
		a.Status = "active"
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO assets (id, tenant_id, name, type, plate, assigned_vehicle, site, status, serial, notes, photo_key)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		a.ID, a.TenantID, a.Name, a.Type, a.Plate, a.AssignedVehicle, a.Site, a.Status, a.Serial, a.Notes, a.PhotoKey)
	if err != nil {
		return catalog.Asset{}, err
	}
	if a.PhotoKey != "" {
		a.PhotoURL = "/api/v1/files/asset/" + a.ID + "/photo"
	}
	return a, nil
}

func (r *CatalogRepo) GetAsset(ctx context.Context, tenantID, id string) (catalog.Asset, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+assetColumns+`
		FROM assets WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	a, err := scanAsset(row.Scan)
	if err != nil {
		return catalog.Asset{}, apperr.NotFound("asset")
	}
	return a, nil
}

func (r *CatalogRepo) UpdateAsset(ctx context.Context, a catalog.Asset) (catalog.Asset, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE assets SET name=$3, type=$4, plate=$5, assigned_vehicle=$6, site=$7, status=$8, serial=$9, notes=$10, photo_key=$11
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		a.ID, a.TenantID, a.Name, a.Type, a.Plate, a.AssignedVehicle, a.Site, a.Status, a.Serial, a.Notes, a.PhotoKey)
	if err != nil {
		return catalog.Asset{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.Asset{}, apperr.NotFound("asset")
	}
	if a.PhotoKey != "" {
		a.PhotoURL = "/api/v1/files/asset/" + a.ID + "/photo"
	}
	return a, nil
}

func (r *CatalogRepo) SetAssetPhotoKey(ctx context.Context, tenantID, id, photoKey string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE assets SET photo_key=$3 WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID, photoKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("asset")
	}
	return nil
}

func (r *CatalogRepo) DeleteAsset(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE assets SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("asset")
	}
	return nil
}

func (r *CatalogRepo) RestoreAsset(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE assets SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("asset")
	}
	return nil
}

func (r *CatalogRepo) CreateVehicleClass(ctx context.Context, c catalog.VehicleClass) (catalog.VehicleClass, error) {
	if c.ID == "" {
		c.ID = ids.New("cls")
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO vehicle_classes (id, tenant_id, name, capacity, fuel_type, marker_color, vehicle_count)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		c.ID, c.TenantID, c.Name, c.Capacity, c.FuelType, c.MarkerColor, c.VehicleCount)
	return c, err
}

func (r *CatalogRepo) UpdateVehicleClass(ctx context.Context, c catalog.VehicleClass) (catalog.VehicleClass, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicle_classes SET name=$3, capacity=$4, fuel_type=$5, marker_color=$6, vehicle_count=$7
		WHERE id=$1 AND tenant_id=$2`,
		c.ID, c.TenantID, c.Name, c.Capacity, c.FuelType, c.MarkerColor, c.VehicleCount)
	if err != nil {
		return catalog.VehicleClass{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.VehicleClass{}, apperr.NotFound("vehicle class")
	}
	return c, nil
}

func (r *CatalogRepo) DeleteVehicleClass(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM vehicle_classes WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle class")
	}
	return nil
}

func (r *CatalogRepo) CreateVehicleGroup(ctx context.Context, g catalog.VehicleGroup) (catalog.VehicleGroup, error) {
	if g.ID == "" {
		g.ID = ids.New("grp")
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO vehicle_groups (id, tenant_id, name, parent, manager, vehicle_count, region)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		g.ID, g.TenantID, g.Name, g.Parent, g.Manager, g.VehicleCount, g.Region)
	return g, err
}

func (r *CatalogRepo) UpdateVehicleGroup(ctx context.Context, g catalog.VehicleGroup) (catalog.VehicleGroup, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE vehicle_groups SET name=$3, parent=$4, manager=$5, vehicle_count=$6, region=$7
		WHERE id=$1 AND tenant_id=$2`,
		g.ID, g.TenantID, g.Name, g.Parent, g.Manager, g.VehicleCount, g.Region)
	if err != nil {
		return catalog.VehicleGroup{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.VehicleGroup{}, apperr.NotFound("vehicle group")
	}
	return g, nil
}

func (r *CatalogRepo) DeleteVehicleGroup(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM vehicle_groups WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("vehicle group")
	}
	return nil
}

func (r *CatalogRepo) CreateCoPair(ctx context.Context, p catalog.CoPair) (catalog.CoPair, error) {
	if p.ID == "" {
		p.ID = ids.New("pair")
	}
	if p.Status == "" {
		p.Status = "active"
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO co_driver_pairs (id, tenant_id, primary_driver, co_driver, vehicle, effective_from, effective_to, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		p.ID, p.TenantID, p.PrimaryDriver, p.CoDriver, p.Vehicle, p.EffectiveFrom, p.EffectiveTo, p.Status)
	return p, err
}

func (r *CatalogRepo) UpdateCoPair(ctx context.Context, p catalog.CoPair) (catalog.CoPair, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE co_driver_pairs SET primary_driver=$3, co_driver=$4, vehicle=$5, effective_from=$6, effective_to=$7, status=$8
		WHERE id=$1 AND tenant_id=$2`,
		p.ID, p.TenantID, p.PrimaryDriver, p.CoDriver, p.Vehicle, p.EffectiveFrom, p.EffectiveTo, p.Status)
	if err != nil {
		return catalog.CoPair{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.CoPair{}, apperr.NotFound("co pair")
	}
	return p, nil
}

func (r *CatalogRepo) CreateWorkOrder(ctx context.Context, w catalog.WorkOrder) (catalog.WorkOrder, error) {
	if w.ID == "" {
		w.ID = ids.New("wo")
	}
	if w.Priority == "" {
		w.Priority = "Medium"
	}
	if w.Status == "" {
		w.Status = "open"
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO work_orders (id, tenant_id, vehicle, type, priority, due, assignee, status, cost,
			odometer_due, meter_interval_km, engine_hours_due, meter_interval_hours, blocks_dispatch)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		w.ID, w.TenantID, w.Vehicle, w.Type, w.Priority, w.Due, w.Assignee, w.Status, w.Cost,
		w.OdometerDue, w.MeterIntervalKm, w.EngineHoursDue, w.MeterIntervalHours, w.BlocksDispatch)
	return w, err
}

func (r *CatalogRepo) GetWorkOrder(ctx context.Context, tenantID, id string) (catalog.WorkOrder, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+workOrderColumns+`
		FROM work_orders WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	w, err := scanWorkOrder(row.Scan)
	if err != nil {
		return catalog.WorkOrder{}, apperr.NotFound("work order")
	}
	return w, nil
}

func (r *CatalogRepo) UpdateWorkOrder(ctx context.Context, w catalog.WorkOrder) (catalog.WorkOrder, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE work_orders SET vehicle=$3, type=$4, priority=$5, due=$6, assignee=$7, status=$8, cost=$9,
			odometer_due=$10, meter_interval_km=$11, engine_hours_due=$12, meter_interval_hours=$13, blocks_dispatch=$14
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		w.ID, w.TenantID, w.Vehicle, w.Type, w.Priority, w.Due, w.Assignee, w.Status, w.Cost,
		w.OdometerDue, w.MeterIntervalKm, w.EngineHoursDue, w.MeterIntervalHours, w.BlocksDispatch)
	if err != nil {
		return catalog.WorkOrder{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.WorkOrder{}, apperr.NotFound("work order")
	}
	return w, nil
}

func (r *CatalogRepo) SoftDeleteWorkOrder(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE work_orders SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("work order")
	}
	return nil
}

func (r *CatalogRepo) RestoreWorkOrder(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE work_orders SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("work order")
	}
	return nil
}

func (r *CatalogRepo) CreateSite(ctx context.Context, s catalog.Site) (catalog.Site, error) {
	if s.ID == "" {
		s.ID = ids.New("site")
	}
	if s.Type == "" {
		s.Type = "depot"
	}
	// Default only when both unset (legacy clients that omit position).
	if s.X == 0 && s.Y == 0 {
		s.X = 50
		s.Y = 50
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO sites (id, tenant_id, name, type, address, city, contact, vehicles_present, hours, x, y, branch_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		s.ID, s.TenantID, s.Name, s.Type, s.Address, s.City, s.Contact, s.VehiclesPresent, s.Hours, s.X, s.Y, s.BranchID)
	return s, err
}

func (r *CatalogRepo) GetSite(ctx context.Context, tenantID, id string) (catalog.Site, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+siteColumns+`
		FROM sites WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	s, err := scanSite(row.Scan)
	if err != nil {
		return catalog.Site{}, apperr.NotFound("site")
	}
	return s, nil
}

func (r *CatalogRepo) UpdateSite(ctx context.Context, s catalog.Site) (catalog.Site, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE sites SET name=$3, type=$4, address=$5, city=$6, contact=$7, vehicles_present=$8, hours=$9, x=$10, y=$11, branch_id=$12
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		s.ID, s.TenantID, s.Name, s.Type, s.Address, s.City, s.Contact, s.VehiclesPresent, s.Hours, s.X, s.Y, s.BranchID)
	if err != nil {
		return catalog.Site{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.Site{}, apperr.NotFound("site")
	}
	return s, nil
}

func (r *CatalogRepo) DeleteSite(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE sites SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("site")
	}
	return nil
}

func (r *CatalogRepo) RestoreSite(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE sites SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("site")
	}
	return nil
}

func (r *CatalogRepo) CreateComplianceDoc(ctx context.Context, d catalog.ComplianceDoc) (catalog.ComplianceDoc, error) {
	if d.ID == "" {
		d.ID = ids.New("doc")
	}
	if d.EntityType == "" {
		d.EntityType = "vehicle"
	}
	if d.Status == "" {
		d.Status = "valid"
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO compliance_docs (id, tenant_id, entity, entity_type, doc, expiry, status,
			entity_id, storage_key, mime_type, size_bytes, original_name)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		d.ID, d.TenantID, d.Entity, d.EntityType, d.Doc, d.Expiry, d.Status,
		d.EntityID, d.StorageKey, d.MimeType, d.SizeBytes, d.OriginalName)
	if err != nil {
		return catalog.ComplianceDoc{}, err
	}
	if d.StorageKey != "" {
		d.DownloadURL = "/api/v1/compliance/documents/" + d.ID + "/download"
	}
	return d, nil
}

func (r *CatalogRepo) GetComplianceDoc(ctx context.Context, tenantID, id string) (catalog.ComplianceDoc, error) {
	var d catalog.ComplianceDoc
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, entity, entity_type, doc, expiry, status,
			entity_id, storage_key, mime_type, size_bytes, original_name
		FROM compliance_docs WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&d.ID, &d.TenantID, &d.Entity, &d.EntityType, &d.Doc, &d.Expiry, &d.Status,
			&d.EntityID, &d.StorageKey, &d.MimeType, &d.SizeBytes, &d.OriginalName)
	if err != nil {
		return catalog.ComplianceDoc{}, apperr.NotFound("document")
	}
	if d.StorageKey != "" {
		d.DownloadURL = "/api/v1/compliance/documents/" + d.ID + "/download"
	}
	return d, nil
}

func newWebhookSigningSecret() string {
	var b [24]byte
	_, _ = rand.Read(b[:])
	return "whsec_" + hex.EncodeToString(b[:])
}

func (r *CatalogRepo) CreateWebhook(ctx context.Context, w catalog.Webhook) (catalog.Webhook, error) {
	if w.ID == "" {
		w.ID = ids.New("wh")
	}
	if w.SuccessRate == 0 {
		w.SuccessRate = 100
	}
	w.SigningSecret = newWebhookSigningSecret()
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO webhooks (id, tenant_id, name, endpoint, events, active, success_rate, last_delivery, deliveries, signing_secret)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		w.ID, w.TenantID, w.Name, w.Endpoint, w.Events, w.Active, w.SuccessRate, w.LastDelivery, w.Deliveries, w.SigningSecret)
	return w, err
}

func (r *CatalogRepo) GetWebhook(ctx context.Context, tenantID, id string) (catalog.Webhook, error) {
	var w catalog.Webhook
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, endpoint, events, active, success_rate, last_delivery, deliveries
		FROM webhooks WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&w.ID, &w.TenantID, &w.Name, &w.Endpoint, &w.Events, &w.Active, &w.SuccessRate, &w.LastDelivery, &w.Deliveries)
	if err != nil {
		return catalog.Webhook{}, apperr.NotFound("webhook")
	}
	return w, nil
}

func (r *CatalogRepo) UpdateWebhook(ctx context.Context, w catalog.Webhook) (catalog.Webhook, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE webhooks SET name=$3, endpoint=$4, events=$5, active=$6, success_rate=$7, last_delivery=$8, deliveries=$9
		WHERE id=$1 AND tenant_id=$2`,
		w.ID, w.TenantID, w.Name, w.Endpoint, w.Events, w.Active, w.SuccessRate, w.LastDelivery, w.Deliveries)
	if err != nil {
		return catalog.Webhook{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.Webhook{}, apperr.NotFound("webhook")
	}
	return w, nil
}

func (r *CatalogRepo) DeleteWebhook(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM webhooks WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("webhook")
	}
	return nil
}

func (r *CatalogRepo) CreateDeviceModel(ctx context.Context, m catalog.DeviceModel) (catalog.DeviceModel, error) {
	if m.ID == "" {
		m.ID = ids.New("model")
	}
	rules, err := normalizeCompatRulesJSON(m.CompatibilityRules)
	if err != nil {
		return catalog.DeviceModel{}, err
	}
	m.CompatibilityRules = rules
	_, err = r.Pool.Exec(ctx, `
		INSERT INTO device_models (
			id, tenant_id, name, manufacturer, protocol, decoder, capabilities, firmware_compat,
			cap_can, cap_fuel_probe, cap_camera, cap_temp, cap_io, cap_backup_battery, cap_immobilize,
			certifications, protocol_notes, compatibility_rules
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18::jsonb)`,
		m.ID, m.TenantID, m.Name, m.Manufacturer, m.Protocol, m.Decoder, m.Capabilities, m.FirmwareCompat,
		m.CapCAN, m.CapFuelProbe, m.CapCamera, m.CapTemp, m.CapIO, m.CapBackupBattery, m.CapImmobilize,
		m.Certifications, m.ProtocolNotes, rules)
	if err != nil {
		return catalog.DeviceModel{}, err
	}
	return m, nil
}

func (r *CatalogRepo) UpdateDeviceModel(ctx context.Context, m catalog.DeviceModel) (catalog.DeviceModel, error) {
	rules, err := normalizeCompatRulesJSON(m.CompatibilityRules)
	if err != nil {
		return catalog.DeviceModel{}, err
	}
	m.CompatibilityRules = rules
	tag, err := r.Pool.Exec(ctx, `
		UPDATE device_models SET name=$3, manufacturer=$4, protocol=$5, decoder=$6, capabilities=$7, firmware_compat=$8,
			cap_can=$9, cap_fuel_probe=$10, cap_camera=$11, cap_temp=$12, cap_io=$13, cap_backup_battery=$14, cap_immobilize=$15,
			certifications=$16, protocol_notes=$17, compatibility_rules=$18::jsonb
		WHERE id=$1 AND tenant_id=$2`,
		m.ID, m.TenantID, m.Name, m.Manufacturer, m.Protocol, m.Decoder, m.Capabilities, m.FirmwareCompat,
		m.CapCAN, m.CapFuelProbe, m.CapCamera, m.CapTemp, m.CapIO, m.CapBackupBattery, m.CapImmobilize,
		m.Certifications, m.ProtocolNotes, rules)
	if err != nil {
		return catalog.DeviceModel{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.DeviceModel{}, apperr.NotFound("device model")
	}
	return m, nil
}

func (r *CatalogRepo) DeleteDeviceModel(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM device_models WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("device model")
	}
	return nil
}

func (r *CatalogRepo) CreateFirmware(ctx context.Context, f catalog.FirmwareRelease) (catalog.FirmwareRelease, error) {
	if f.ID == "" {
		f.ID = ids.New("fw")
	}
	if f.Rollout == "" {
		f.Rollout = "draft"
	}
	if f.Released == "" {
		f.Released = time.Now().UTC().Format("2006-01-02")
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO firmware_releases (id, tenant_id, version, model, rollout, size, released, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		f.ID, f.TenantID, f.Version, f.Model, f.Rollout, f.Size, f.Released, f.Notes)
	return f, err
}

func (r *CatalogRepo) CreateOtaCampaign(ctx context.Context, c catalog.OtaCampaign) (catalog.OtaCampaign, error) {
	if c.ID == "" {
		c.ID = ids.New("ota")
	}
	if c.Status == "" {
		c.Status = "scheduled"
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO ota_campaigns (id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		c.ID, c.TenantID, c.Name, c.Model, c.Firmware, c.Targets, c.Progress, c.Success, c.Failed, c.Status, c.CreatedBy)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	n, err := r.seedOtaDevices(ctx, tx, c.TenantID, c.ID, c.Model)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	if n > 0 {
		c.Targets = n
		_, err = tx.Exec(ctx, `UPDATE ota_campaigns SET targets=$3 WHERE id=$1 AND tenant_id=$2`, c.ID, c.TenantID, n)
		if err != nil {
			return catalog.OtaCampaign{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.OtaCampaign{}, err
	}
	return c, nil
}

// seedOtaDevices inserts pending device rows matching campaign model (or all tenant devices when model empty).
func (r *CatalogRepo) seedOtaDevices(ctx context.Context, tx pgx.Tx, tenantID, campaignID, model string) (int, error) {
	q := `SELECT id, COALESCE(serial,'') FROM devices WHERE tenant_id=$1`
	args := []any{tenantID}
	if strings.TrimSpace(model) != "" {
		q += ` AND (model=$2 OR model='')`
		args = append(args, model)
	}
	q += ` ORDER BY imei LIMIT 5000`
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	now := time.Now().UTC()
	for rows.Next() {
		var deviceID, serial string
		if err := rows.Scan(&deviceID, &serial); err != nil {
			return 0, err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO ota_campaign_devices (campaign_id, tenant_id, device_id, serial, state, message, updated_at)
			VALUES ($1,$2,$3,$4,'pending',$5,$6)
			ON CONFLICT (campaign_id, device_id) DO NOTHING`,
			campaignID, tenantID, deviceID, serial, "queued for push", now)
		if err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

func (r *CatalogRepo) EnsureOtaDevices(ctx context.Context, tenantID, campaignID, model string) (int, error) {
	var count int
	_ = r.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ota_campaign_devices WHERE tenant_id=$1 AND campaign_id=$2`,
		tenantID, campaignID).Scan(&count)
	if count > 0 {
		return count, nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	n, err := r.seedOtaDevices(ctx, tx, tenantID, campaignID, model)
	if err != nil {
		return 0, err
	}
	if n > 0 {
		_, err = tx.Exec(ctx, `UPDATE ota_campaigns SET targets=$3 WHERE id=$1 AND tenant_id=$2`, campaignID, tenantID, n)
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *CatalogRepo) ResetFailedOtaDevices(ctx context.Context, tenantID, campaignID string) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE ota_campaign_devices
		SET state='pending', message='queued for push', command_id='', sent_at=NULL, terminal_at=NULL, updated_at=now()
		WHERE tenant_id=$1 AND campaign_id=$2 AND state='failed'`, tenantID, campaignID)
	return err
}

func (r *CatalogRepo) GetOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	var c catalog.OtaCampaign
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, model, firmware, targets, progress, success, failed, status, created_by
		FROM ota_campaigns WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&c.ID, &c.TenantID, &c.Name, &c.Model, &c.Firmware, &c.Targets, &c.Progress, &c.Success, &c.Failed, &c.Status, &c.CreatedBy)
	if err != nil {
		return catalog.OtaCampaign{}, apperr.NotFound("ota campaign")
	}
	return c, nil
}

func (r *CatalogRepo) UpdateOtaCampaign(ctx context.Context, c catalog.OtaCampaign) (catalog.OtaCampaign, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE ota_campaigns SET name=$3, model=$4, firmware=$5, targets=$6, progress=$7, success=$8, failed=$9, status=$10, created_by=$11
		WHERE id=$1 AND tenant_id=$2`,
		c.ID, c.TenantID, c.Name, c.Model, c.Firmware, c.Targets, c.Progress, c.Success, c.Failed, c.Status, c.CreatedBy)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.OtaCampaign{}, apperr.NotFound("ota campaign")
	}
	return c, nil
}

func (r *CatalogRepo) CreateOrgUser(ctx context.Context, u catalog.OrgUser) (catalog.OrgUser, error) {
	if u.ID == "" {
		u.ID = ids.New("usr")
	}
	if u.Role == "" {
		u.Role = "Dispatcher"
	}
	if u.Status == "" {
		u.Status = "invited"
	}

	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return catalog.OrgUser{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	authID := u.UserID
	if authID == "" {
		var existing string
		_ = tx.QueryRow(ctx, `SELECT id FROM users WHERE email=$1`, u.Email).Scan(&existing)
		if existing != "" {
			authID = existing
		} else {
			authID = u.ID
			if _, err := tx.Exec(ctx, `
				INSERT INTO users (id, email, name, password_hash, status)
				VALUES ($1,$2,$3,'',$4)`,
				authID, u.Email, u.Name, u.Status); err != nil {
				return catalog.OrgUser{}, err
			}
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_memberships (tenant_id, user_id, role)
		VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		u.TenantID, authID, u.Role); err != nil {
		return catalog.OrgUser{}, err
	}

	u.UserID = authID
	u.MFA = false
	u.MFAEnabled = false
	if _, err := tx.Exec(ctx, `
		INSERT INTO org_users (id, tenant_id, user_id, name, email, role, status, mfa, last_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		u.ID, u.TenantID, u.UserID, u.Name, u.Email, u.Role, u.Status, false, u.LastActive); err != nil {
		return catalog.OrgUser{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.OrgUser{}, err
	}
	return u, nil
}

func (r *CatalogRepo) UpdateOrgUser(ctx context.Context, u catalog.OrgUser) (catalog.OrgUser, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return catalog.OrgUser{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var linkedUserID string
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(user_id, '') FROM org_users WHERE id=$1 AND tenant_id=$2`,
		u.ID, u.TenantID).Scan(&linkedUserID)
	if err != nil {
		return catalog.OrgUser{}, apperr.NotFound("user")
	}

	mfaCache := false
	if linkedUserID != "" {
		_ = tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM user_mfa m WHERE m.user_id=$1 AND m.enabled_at IS NOT NULL
			)`, linkedUserID).Scan(&mfaCache)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE org_users SET name=$3, email=$4, role=$5, status=$6, mfa=$7, last_active=$8
		WHERE id=$1 AND tenant_id=$2`,
		u.ID, u.TenantID, u.Name, u.Email, u.Role, u.Status, mfaCache, u.LastActive)
	if err != nil {
		return catalog.OrgUser{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.OrgUser{}, apperr.NotFound("user")
	}
	u.MFA = mfaCache
	u.MFAEnabled = mfaCache

	if linkedUserID != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET name=$2, email=$3, status=$4 WHERE id=$1`,
			linkedUserID, u.Name, u.Email, u.Status); err != nil {
			return catalog.OrgUser{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE tenant_memberships SET role=$3 WHERE tenant_id=$1 AND user_id=$2`,
			u.TenantID, linkedUserID, u.Role); err != nil {
			return catalog.OrgUser{}, err
		}
		u.UserID = linkedUserID
	}

	if err := tx.Commit(ctx); err != nil {
		return catalog.OrgUser{}, err
	}
	return u, nil
}

func newAPIKeySecret() (prefix, secret, hash string) {
	var b [16]byte
	_, _ = rand.Read(b[:])
	secret = "ost_" + hex.EncodeToString(b[:])
	prefix = auth.APIKeyPrefix(secret)
	hash = auth.HashAPIKey(secret)
	return prefix, secret, hash
}

func (r *CatalogRepo) CreateApiKey(ctx context.Context, k catalog.ApiKey) (catalog.ApiKey, error) {
	if err := auth.ValidateAPIKeyScopes(k.Scopes); err != nil {
		return catalog.ApiKey{}, err
	}
	if k.ID == "" {
		k.ID = ids.New("key")
	}
	prefix, secret, hash := newAPIKeySecret()
	k.Prefix = prefix
	k.Secret = secret
	if k.Status == "" {
		k.Status = "active"
	}
	if k.Created == "" {
		k.Created = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO api_keys (id, tenant_id, name, prefix, scopes, created, last_used, status, secret_hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		k.ID, k.TenantID, k.Name, k.Prefix, k.Scopes, k.Created, k.LastUsed, k.Status, hash)
	return k, err
}

func (r *CatalogRepo) GetApiKey(ctx context.Context, tenantID, id string) (catalog.ApiKey, error) {
	var k catalog.ApiKey
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, prefix, scopes, created, last_used, status
		FROM api_keys WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&k.ID, &k.TenantID, &k.Name, &k.Prefix, &k.Scopes, &k.Created, &k.LastUsed, &k.Status)
	if err != nil {
		return catalog.ApiKey{}, apperr.NotFound("api key")
	}
	return k, nil
}

func (r *CatalogRepo) UpdateApiKey(ctx context.Context, k catalog.ApiKey) (catalog.ApiKey, error) {
	if err := auth.ValidateAPIKeyScopes(k.Scopes); err != nil {
		return catalog.ApiKey{}, err
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE api_keys SET name=$3, prefix=$4, scopes=$5, created=$6, last_used=$7, status=$8
		WHERE id=$1 AND tenant_id=$2`,
		k.ID, k.TenantID, k.Name, k.Prefix, k.Scopes, k.Created, k.LastUsed, k.Status)
	if err != nil {
		return catalog.ApiKey{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.ApiKey{}, apperr.NotFound("api key")
	}
	return k, nil
}

func (r *CatalogRepo) UpdateApiKeySecret(ctx context.Context, tenantID, id, prefix, hash string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE api_keys SET prefix=$3, secret_hash=$4, status='active'
		WHERE id=$1 AND tenant_id=$2`, id, tenantID, prefix, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("api key")
	}
	return nil
}

// FindActiveByPrefix implements auth.APIKeyLookup.
func (r *CatalogRepo) FindActiveByPrefix(ctx context.Context, prefix string) (auth.APIKeyRecord, error) {
	var rec auth.APIKeyRecord
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, prefix, scopes, status, secret_hash
		FROM api_keys
		WHERE prefix=$1 AND status='active' AND secret_hash <> ''
		LIMIT 1`, prefix).
		Scan(&rec.ID, &rec.TenantID, &rec.Name, &rec.Prefix, &rec.Scopes, &rec.Status, &rec.SecretHash)
	if err != nil {
		return auth.APIKeyRecord{}, apperr.Unauthorized("invalid api key")
	}
	return rec, nil
}

// TouchLastUsed implements auth.APIKeyLookup.
func (r *CatalogRepo) TouchLastUsed(ctx context.Context, id, at string) error {
	_, err := r.Pool.Exec(ctx, `UPDATE api_keys SET last_used=$2 WHERE id=$1`, id, at)
	return err
}

func (r *CatalogRepo) CreateFeatureFlag(ctx context.Context, f catalog.FeatureFlag) (catalog.FeatureFlag, error) {
	if f.ID == "" {
		f.ID = ids.New("flag")
	}
	if f.Env == "" {
		f.Env = "prod"
	}
	if f.Updated == "" {
		f.Updated = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO feature_flags (id, tenant_id, name, env, enabled, rollout_pct, owner, updated)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		f.ID, f.TenantID, f.Name, f.Env, f.Enabled, f.RolloutPct, f.Owner, f.Updated)
	return f, err
}

func (r *CatalogRepo) UpdateFeatureFlag(ctx context.Context, f catalog.FeatureFlag) (catalog.FeatureFlag, error) {
	f.Updated = time.Now().UTC().Format(time.RFC3339)
	tag, err := r.Pool.Exec(ctx, `
		UPDATE feature_flags SET name=$3, env=$4, enabled=$5, rollout_pct=$6, owner=$7, updated=$8
		WHERE id=$1 AND tenant_id=$2`,
		f.ID, f.TenantID, f.Name, f.Env, f.Enabled, f.RolloutPct, f.Owner, f.Updated)
	if err != nil {
		return catalog.FeatureFlag{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.FeatureFlag{}, apperr.NotFound("feature flag")
	}
	return f, nil
}

func (r *CatalogRepo) DeleteFeatureFlag(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM feature_flags WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("feature flag")
	}
	return nil
}

func (r *CatalogRepo) CreateGdprRequest(ctx context.Context, g catalog.GdprRequest) (catalog.GdprRequest, error) {
	if g.ID == "" {
		g.ID = ids.New("gdpr")
	}
	if g.Type == "" {
		g.Type = "export"
	}
	if g.Status == "" {
		g.Status = "queued"
	}
	if g.Requested == "" {
		g.Requested = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO gdpr_requests (id, tenant_id, type, subject, status, requested, due)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		g.ID, g.TenantID, g.Type, g.Subject, g.Status, g.Requested, g.Due)
	return g, err
}

func (r *CatalogRepo) CreateSsoConnection(ctx context.Context, s catalog.SsoConnection) (catalog.SsoConnection, error) {
	if s.ID == "" {
		s.ID = ids.New("sso")
	}
	if s.Protocol == "" {
		s.Protocol = "oidc"
	}
	if s.Status == "" {
		s.Status = "active"
	}
	if s.DefaultRole == "" {
		s.DefaultRole = "Viewer"
	}
	s.ClientSecret = r.sealSecret(s.ClientSecret)
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO sso_connections (id, tenant_id, name, protocol, status, domain, last_sync, metadata_url, scim_base_url, client_id, client_secret, redirect_uri, default_role)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		s.ID, s.TenantID, s.Name, s.Protocol, s.Status, s.Domain, s.LastSync, s.MetadataURL, s.ScimBaseURL, s.ClientID, s.ClientSecret, s.RedirectURI, s.DefaultRole)
	return s, err
}

func (r *CatalogRepo) GetSsoConnection(ctx context.Context, tenantID, id string) (catalog.SsoConnection, error) {
	var s catalog.SsoConnection
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, protocol, status, domain, last_sync,
		       COALESCE(metadata_url,''), COALESCE(scim_base_url,''),
		       COALESCE(client_id,''), COALESCE(client_secret,''), COALESCE(redirect_uri,''),
		       COALESCE(default_role,'Viewer'),
		       (COALESCE(scim_token_hash,'') <> '')
		FROM sso_connections WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Status, &s.Domain, &s.LastSync,
			&s.MetadataURL, &s.ScimBaseURL, &s.ClientID, &s.ClientSecret, &s.RedirectURI, &s.DefaultRole, &s.ScimTokenConfigured)
	if err != nil {
		return catalog.SsoConnection{}, apperr.NotFound("sso connection")
	}
	return s, nil
}

func (r *CatalogRepo) UpdateSsoConnection(ctx context.Context, s catalog.SsoConnection) (catalog.SsoConnection, error) {
	// Preserve secret when client omits it on PATCH.
	if s.ClientSecret == "" {
		existing, err := r.GetSsoConnection(ctx, s.TenantID, s.ID)
		if err == nil {
			s.ClientSecret = existing.ClientSecret
			if s.DefaultRole == "" {
				s.DefaultRole = existing.DefaultRole
			}
			s.ScimTokenConfigured = existing.ScimTokenConfigured
		}
	}
	if s.DefaultRole == "" {
		s.DefaultRole = "Viewer"
	}
	s.ClientSecret = r.sealSecret(s.ClientSecret)
	tag, err := r.Pool.Exec(ctx, `
		UPDATE sso_connections SET name=$3, protocol=$4, status=$5, domain=$6, last_sync=$7,
		    metadata_url=$8, scim_base_url=$9, client_id=$10, client_secret=$11, redirect_uri=$12, default_role=$13
		WHERE id=$1 AND tenant_id=$2`,
		s.ID, s.TenantID, s.Name, s.Protocol, s.Status, s.Domain, s.LastSync, s.MetadataURL, s.ScimBaseURL, s.ClientID, s.ClientSecret, s.RedirectURI, s.DefaultRole)
	if err != nil {
		return catalog.SsoConnection{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.SsoConnection{}, apperr.NotFound("sso connection")
	}
	s.ClientSecret = ""
	return s, nil
}

// FindActiveSsoByDomain returns an active OIDC connection for login (cross-tenant by email domain).
func (r *CatalogRepo) FindActiveSsoByDomain(ctx context.Context, domain string) (catalog.SsoConnection, error) {
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "@")
	var s catalog.SsoConnection
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, protocol, status, domain, last_sync,
		       COALESCE(metadata_url,''), COALESCE(scim_base_url,''),
		       COALESCE(client_id,''), COALESCE(client_secret,''), COALESCE(redirect_uri,''),
		       COALESCE(default_role,'Viewer')
		FROM sso_connections
		WHERE lower(domain)=$1 AND lower(status) IN ('active','connected')
		ORDER BY id
		LIMIT 1`, domain).
		Scan(&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Status, &s.Domain, &s.LastSync,
			&s.MetadataURL, &s.ScimBaseURL, &s.ClientID, &s.ClientSecret, &s.RedirectURI, &s.DefaultRole)
	if err != nil {
		return catalog.SsoConnection{}, apperr.NotFound("sso connection")
	}
	return s, nil
}

// GetSsoByID loads a connection without tenant scope (login callback).
func (r *CatalogRepo) GetSsoByID(ctx context.Context, id string) (catalog.SsoConnection, error) {
	var s catalog.SsoConnection
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, name, protocol, status, domain, last_sync,
		       COALESCE(metadata_url,''), COALESCE(scim_base_url,''),
		       COALESCE(client_id,''), COALESCE(client_secret,''), COALESCE(redirect_uri,''),
		       COALESCE(default_role,'Viewer')
		FROM sso_connections WHERE id=$1`, id).
		Scan(&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Status, &s.Domain, &s.LastSync,
			&s.MetadataURL, &s.ScimBaseURL, &s.ClientID, &s.ClientSecret, &s.RedirectURI, &s.DefaultRole)
	if err != nil {
		return catalog.SsoConnection{}, apperr.NotFound("sso connection")
	}
	return s, nil
}

func newScimTokenSecret() (prefix, secret, hash string) {
	var b [24]byte
	_, _ = rand.Read(b[:])
	secret = "scim_" + hex.EncodeToString(b[:])
	prefix = auth.APIKeyPrefix(secret)
	hash = auth.HashAPIKey(secret)
	return prefix, secret, hash
}

// RotateScimToken issues a new SCIM bearer secret (shown once).
func (r *CatalogRepo) RotateScimToken(ctx context.Context, tenantID, id, scimBaseURL string) (catalog.SsoConnection, error) {
	s, err := r.GetSsoConnection(ctx, tenantID, id)
	if err != nil {
		return catalog.SsoConnection{}, err
	}
	prefix, secret, hash := newScimTokenSecret()
	now := time.Now().UTC()
	base := strings.TrimSpace(scimBaseURL)
	if base == "" {
		base = s.ScimBaseURL
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE sso_connections
		SET scim_token_hash=$3, scim_token_prefix=$4, scim_token_created_at=$5,
		    scim_base_url=CASE WHEN $6='' THEN scim_base_url ELSE $6 END
		WHERE id=$1 AND tenant_id=$2`,
		id, tenantID, hash, prefix, now, base)
	if err != nil {
		return catalog.SsoConnection{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.SsoConnection{}, apperr.NotFound("sso connection")
	}
	if base != "" {
		s.ScimBaseURL = base
	}
	s.ScimTokenConfigured = true
	s.ScimToken = secret
	s.ClientSecret = ""
	return s, nil
}

// FindActiveByScimPrefix resolves a SCIM bearer token by prefix (auth.APIKeyLookup-style).
func (r *CatalogRepo) FindActiveByScimPrefix(ctx context.Context, prefix string) (tenantID, connectionID, hash string, err error) {
	err = r.Pool.QueryRow(ctx, `
		SELECT tenant_id, id, scim_token_hash
		FROM sso_connections
		WHERE scim_token_prefix=$1 AND scim_token_hash <> '' AND lower(status) IN ('active','connected')
		LIMIT 1`, prefix).Scan(&tenantID, &connectionID, &hash)
	if err != nil {
		return "", "", "", apperr.Unauthorized("invalid scim token")
	}
	return tenantID, connectionID, hash, nil
}

func (r *CatalogRepo) DeleteSsoConnection(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM sso_connections WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("sso connection")
	}
	return nil
}

func (r *CatalogRepo) CreateAlertRule(ctx context.Context, rule catalog.AlertRule) (catalog.AlertRule, error) {
	if rule.ID == "" {
		rule.ID = ids.New("rule")
	}
	if rule.RuleType == "" {
		rule.RuleType = "overspeed"
	}
	rule.Threshold = catalog.DefaultAlertRuleThreshold(rule.RuleType, rule.Threshold)
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO alert_rules (id, tenant_id, name, rule_type, threshold, active)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		rule.ID, rule.TenantID, rule.Name, rule.RuleType, rule.Threshold, rule.Active)
	return rule, err
}

func (r *CatalogRepo) UpdateAlertRule(ctx context.Context, rule catalog.AlertRule) (catalog.AlertRule, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE alert_rules SET name=$3, rule_type=$4, threshold=$5, active=$6
		WHERE id=$1 AND tenant_id=$2`,
		rule.ID, rule.TenantID, rule.Name, rule.RuleType, rule.Threshold, rule.Active)
	if err != nil {
		return catalog.AlertRule{}, err
	}
	if tag.RowsAffected() == 0 {
		return catalog.AlertRule{}, apperr.NotFound("alert rule")
	}
	return rule, nil
}

func (r *CatalogRepo) DeleteAlertRule(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `DELETE FROM alert_rules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("alert rule")
	}
	return nil
}

// CatalogService mutation methods.

func (s *CatalogService) CreateDriver(ctx context.Context, tenantID string, d catalog.Driver) (catalog.Driver, error) {
	d.ID = ""
	d.TenantID = tenantID
	return s.Repo.CreateDriver(ctx, d)
}
func (s *CatalogService) GetDriver(ctx context.Context, tenantID, id string) (catalog.Driver, error) {
	return s.Repo.GetDriver(ctx, tenantID, id)
}
func (s *CatalogService) UpdateDriver(ctx context.Context, tenantID string, d catalog.Driver) (catalog.Driver, error) {
	d.TenantID = tenantID
	return s.Repo.UpdateDriver(ctx, d)
}
func (s *CatalogService) SoftDeleteDriver(ctx context.Context, tenantID, id string) error {
	return s.Repo.SoftDeleteDriver(ctx, tenantID, id)
}
func (s *CatalogService) RestoreDriver(ctx context.Context, tenantID, id string) error {
	return s.Repo.RestoreDriver(ctx, tenantID, id)
}
func (s *CatalogService) SetDriverPhotoKey(ctx context.Context, tenantID, id, photoKey string) (catalog.Driver, error) {
	if err := s.Repo.SetDriverPhotoKey(ctx, tenantID, id, photoKey); err != nil {
		return catalog.Driver{}, err
	}
	return s.Repo.GetDriver(ctx, tenantID, id)
}

// AssignVehicle links a driver to a vehicle: sets vehicles.driver_id and drivers.vehicle_plate.
func (s *CatalogService) AssignVehicle(ctx context.Context, tenantID, driverID, vehicleID string) (catalog.Driver, error) {
	d, err := s.Repo.GetDriver(ctx, tenantID, driverID)
	if err != nil {
		return catalog.Driver{}, err
	}
	var plate string
	err = s.Repo.Pool.QueryRow(ctx, `
		SELECT plate FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&plate)
	if err != nil {
		return catalog.Driver{}, apperr.NotFound("vehicle")
	}
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return catalog.Driver{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Clear this driver from any other vehicle.
	_, err = tx.Exec(ctx, `
		UPDATE vehicles SET driver_id='', updated_at=now()
		WHERE tenant_id=$1 AND driver_id=$2 AND id<>$3`, tenantID, driverID, vehicleID)
	if err != nil {
		return catalog.Driver{}, err
	}
	// Clear previous driver's plate if this vehicle had someone else.
	var prevDriver string
	_ = tx.QueryRow(ctx, `
		SELECT driver_id FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&prevDriver)
	if prevDriver != "" && prevDriver != driverID {
		_, _ = tx.Exec(ctx, `
			UPDATE drivers SET vehicle_plate=''
			WHERE id=$1 AND tenant_id=$2`, prevDriver, tenantID)
	}
	_, err = tx.Exec(ctx, `
		UPDATE vehicles SET driver_id=$3, updated_at=now()
		WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID, driverID)
	if err != nil {
		return catalog.Driver{}, err
	}
	d.VehiclePlate = plate
	d.TenantID = tenantID
	_, err = tx.Exec(ctx, `
		UPDATE drivers SET vehicle_plate=$3
		WHERE id=$1 AND tenant_id=$2`, driverID, tenantID, plate)
	if err != nil {
		return catalog.Driver{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Driver{}, err
	}
	return d, nil
}

func (s *CatalogService) CreateAsset(ctx context.Context, tenantID string, a catalog.Asset) (catalog.Asset, error) {
	a.ID = ""
	a.TenantID = tenantID
	return s.Repo.CreateAsset(ctx, a)
}
func (s *CatalogService) GetAsset(ctx context.Context, tenantID, id string) (catalog.Asset, error) {
	return s.Repo.GetAsset(ctx, tenantID, id)
}
func (s *CatalogService) UpdateAsset(ctx context.Context, tenantID string, a catalog.Asset) (catalog.Asset, error) {
	a.TenantID = tenantID
	return s.Repo.UpdateAsset(ctx, a)
}
func (s *CatalogService) DeleteAsset(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteAsset(ctx, tenantID, id)
}
func (s *CatalogService) RestoreAsset(ctx context.Context, tenantID, id string) error {
	return s.Repo.RestoreAsset(ctx, tenantID, id)
}
func (s *CatalogService) SetAssetPhotoKey(ctx context.Context, tenantID, id, photoKey string) (catalog.Asset, error) {
	if err := s.Repo.SetAssetPhotoKey(ctx, tenantID, id, photoKey); err != nil {
		return catalog.Asset{}, err
	}
	return s.Repo.GetAsset(ctx, tenantID, id)
}

func (s *CatalogService) CreateVehicleClass(ctx context.Context, tenantID string, c catalog.VehicleClass) (catalog.VehicleClass, error) {
	c.ID = ""
	c.TenantID = tenantID
	return s.Repo.CreateVehicleClass(ctx, c)
}
func (s *CatalogService) UpdateVehicleClass(ctx context.Context, tenantID string, c catalog.VehicleClass) (catalog.VehicleClass, error) {
	c.TenantID = tenantID
	return s.Repo.UpdateVehicleClass(ctx, c)
}
func (s *CatalogService) DeleteVehicleClass(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteVehicleClass(ctx, tenantID, id)
}

func (s *CatalogService) CreateVehicleGroup(ctx context.Context, tenantID string, g catalog.VehicleGroup) (catalog.VehicleGroup, error) {
	g.ID = ""
	g.TenantID = tenantID
	return s.Repo.CreateVehicleGroup(ctx, g)
}
func (s *CatalogService) UpdateVehicleGroup(ctx context.Context, tenantID string, g catalog.VehicleGroup) (catalog.VehicleGroup, error) {
	g.TenantID = tenantID
	return s.Repo.UpdateVehicleGroup(ctx, g)
}
func (s *CatalogService) DeleteVehicleGroup(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteVehicleGroup(ctx, tenantID, id)
}

func (s *CatalogService) CreateCoPair(ctx context.Context, tenantID string, p catalog.CoPair) (catalog.CoPair, error) {
	p.ID = ""
	p.TenantID = tenantID
	return s.Repo.CreateCoPair(ctx, p)
}
func (s *CatalogService) UpdateCoPair(ctx context.Context, tenantID string, p catalog.CoPair) (catalog.CoPair, error) {
	p.TenantID = tenantID
	return s.Repo.UpdateCoPair(ctx, p)
}

func (s *CatalogService) CreateWorkOrder(ctx context.Context, tenantID string, w catalog.WorkOrder) (catalog.WorkOrder, error) {
	w.ID = ""
	w.TenantID = tenantID
	return s.Repo.CreateWorkOrder(ctx, w)
}
func (s *CatalogService) GetWorkOrder(ctx context.Context, tenantID, id string) (catalog.WorkOrder, error) {
	return s.Repo.GetWorkOrder(ctx, tenantID, id)
}
func (s *CatalogService) UpdateWorkOrder(ctx context.Context, tenantID string, w catalog.WorkOrder) (catalog.WorkOrder, error) {
	w.TenantID = tenantID
	return s.Repo.UpdateWorkOrder(ctx, w)
}
func (s *CatalogService) SoftDeleteWorkOrder(ctx context.Context, tenantID, id string) error {
	return s.Repo.SoftDeleteWorkOrder(ctx, tenantID, id)
}
func (s *CatalogService) RestoreWorkOrder(ctx context.Context, tenantID, id string) error {
	return s.Repo.RestoreWorkOrder(ctx, tenantID, id)
}

func (s *CatalogService) CreateSite(ctx context.Context, tenantID string, site catalog.Site) (catalog.Site, error) {
	site.ID = ""
	site.TenantID = tenantID
	return s.Repo.CreateSite(ctx, site)
}
func (s *CatalogService) GetSite(ctx context.Context, tenantID, id string) (catalog.Site, error) {
	return s.Repo.GetSite(ctx, tenantID, id)
}
func (s *CatalogService) UpdateSite(ctx context.Context, tenantID string, site catalog.Site) (catalog.Site, error) {
	site.TenantID = tenantID
	return s.Repo.UpdateSite(ctx, site)
}
func (s *CatalogService) DeleteSite(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteSite(ctx, tenantID, id)
}
func (s *CatalogService) RestoreSite(ctx context.Context, tenantID, id string) error {
	return s.Repo.RestoreSite(ctx, tenantID, id)
}

func (s *CatalogService) CreateComplianceDoc(ctx context.Context, tenantID string, d catalog.ComplianceDoc) (catalog.ComplianceDoc, error) {
	d.ID = ""
	d.TenantID = tenantID
	return s.Repo.CreateComplianceDoc(ctx, d)
}
func (s *CatalogService) GetComplianceDoc(ctx context.Context, tenantID, id string) (catalog.ComplianceDoc, error) {
	return s.Repo.GetComplianceDoc(ctx, tenantID, id)
}

func (s *CatalogService) CreateWebhook(ctx context.Context, tenantID string, w catalog.Webhook) (catalog.Webhook, error) {
	w.ID = ""
	w.TenantID = tenantID
	return s.Repo.CreateWebhook(ctx, w)
}
func (s *CatalogService) GetWebhook(ctx context.Context, tenantID, id string) (catalog.Webhook, error) {
	return s.Repo.GetWebhook(ctx, tenantID, id)
}
func (s *CatalogService) UpdateWebhook(ctx context.Context, tenantID string, w catalog.Webhook) (catalog.Webhook, error) {
	w.TenantID = tenantID
	return s.Repo.UpdateWebhook(ctx, w)
}
func (s *CatalogService) DeleteWebhook(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteWebhook(ctx, tenantID, id)
}

func (s *CatalogService) CreateDeviceModel(ctx context.Context, tenantID string, m catalog.DeviceModel) (catalog.DeviceModel, error) {
	m.ID = ""
	m.TenantID = tenantID
	if !m.CatalogDepth {
		clearDeviceModelDepth(&m)
	}
	return s.Repo.CreateDeviceModel(ctx, m)
}
func (s *CatalogService) UpdateDeviceModel(ctx context.Context, tenantID string, m catalog.DeviceModel) (catalog.DeviceModel, error) {
	m.TenantID = tenantID
	cur, err := s.Repo.GetDeviceModel(ctx, tenantID, m.ID)
	if err != nil {
		return catalog.DeviceModel{}, err
	}
	if m.Name != "" {
		cur.Name = m.Name
	}
	if m.Manufacturer != "" {
		cur.Manufacturer = m.Manufacturer
	}
	if m.Protocol != "" {
		cur.Protocol = m.Protocol
	}
	// Optional legacy strings: apply when non-empty so basic PATCH does not wipe them.
	if m.Decoder != "" {
		cur.Decoder = m.Decoder
	}
	if m.Capabilities != "" {
		cur.Capabilities = m.Capabilities
	}
	if m.FirmwareCompat != "" {
		cur.FirmwareCompat = m.FirmwareCompat
	}
	if m.CatalogDepth {
		cur.CapCAN = m.CapCAN
		cur.CapFuelProbe = m.CapFuelProbe
		cur.CapCamera = m.CapCamera
		cur.CapTemp = m.CapTemp
		cur.CapIO = m.CapIO
		cur.CapBackupBattery = m.CapBackupBattery
		cur.CapImmobilize = m.CapImmobilize
		cur.Certifications = m.Certifications
		cur.ProtocolNotes = m.ProtocolNotes
		cur.CompatibilityRules = m.CompatibilityRules
	}
	return s.Repo.UpdateDeviceModel(ctx, cur)
}
func (s *CatalogService) DeleteDeviceModel(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteDeviceModel(ctx, tenantID, id)
}

func clearDeviceModelDepth(m *catalog.DeviceModel) {
	m.CapCAN = false
	m.CapFuelProbe = false
	m.CapCamera = false
	m.CapTemp = false
	m.CapIO = false
	m.CapBackupBattery = false
	m.CapImmobilize = false
	m.Certifications = ""
	m.ProtocolNotes = ""
	m.CompatibilityRules = "{}"
}

// normalizeCompatRules trims DB text to a JSON object string for API responses.
func normalizeCompatRules(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return "{}"
	}
	return s
}

// normalizeCompatRulesJSON validates compatibility rules JSON (object) for persistence.
func normalizeCompatRulesJSON(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return "{}", nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return "", apperr.Validation("compatibilityRules must be valid JSON")
	}
	switch v.(type) {
	case map[string]any:
		// ok
	default:
		return "", apperr.Validation("compatibilityRules must be a JSON object")
	}
	compact, err := json.Marshal(v)
	if err != nil {
		return "", apperr.Validation("compatibilityRules must be valid JSON")
	}
	return string(compact), nil
}

func (s *CatalogService) CreateFirmware(ctx context.Context, tenantID string, f catalog.FirmwareRelease) (catalog.FirmwareRelease, error) {
	f.ID = ""
	f.TenantID = tenantID
	return s.Repo.CreateFirmware(ctx, f)
}

func (s *CatalogService) CreateOtaCampaign(ctx context.Context, tenantID string, c catalog.OtaCampaign) (catalog.OtaCampaign, error) {
	c.ID = ""
	c.TenantID = tenantID
	return s.Repo.CreateOtaCampaign(ctx, c)
}
func (s *CatalogService) GetOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	return s.Repo.GetOtaCampaign(ctx, tenantID, id)
}
func (s *CatalogService) ListOtaCampaignDevices(ctx context.Context, tenantID, campaignID string) ([]catalog.OtaDeviceStatus, error) {
	c, err := s.Repo.GetOtaCampaign(ctx, tenantID, campaignID)
	if err != nil {
		return nil, err
	}
	_, _ = s.Repo.EnsureOtaDevices(ctx, tenantID, campaignID, c.Model)
	return s.Repo.ListOtaCampaignDevices(ctx, tenantID, campaignID)
}
func (s *CatalogService) setOtaStatus(ctx context.Context, tenantID, id, status string) (catalog.OtaCampaign, error) {
	c, err := s.Repo.GetOtaCampaign(ctx, tenantID, id)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	c.Status = status
	return s.Repo.UpdateOtaCampaign(ctx, c)
}

func (s *CatalogService) DuplicateOtaCampaign(ctx context.Context, tenantID, id string) (catalog.OtaCampaign, error) {
	c, err := s.Repo.GetOtaCampaign(ctx, tenantID, id)
	if err != nil {
		return catalog.OtaCampaign{}, err
	}
	c.ID = ""
	c.Name = c.Name + " (copy)"
	c.Progress = 0
	c.Success = 0
	c.Failed = 0
	c.Status = "scheduled"
	return s.Repo.CreateOtaCampaign(ctx, c)
}

func (s *CatalogService) CreateOrgUser(ctx context.Context, tenantID string, u catalog.OrgUser) (catalog.OrgUser, error) {
	u.ID = ""
	u.TenantID = tenantID
	return s.Repo.CreateOrgUser(ctx, u)
}
func (s *CatalogService) GetOrgUser(ctx context.Context, tenantID, id string) (catalog.OrgUser, error) {
	return s.Repo.GetOrgUser(ctx, tenantID, id)
}
func (s *CatalogService) UpdateOrgUser(ctx context.Context, tenantID string, u catalog.OrgUser) (catalog.OrgUser, error) {
	u.TenantID = tenantID
	return s.Repo.UpdateOrgUser(ctx, u)
}

func (s *CatalogService) CreateApiKey(ctx context.Context, tenantID string, k catalog.ApiKey) (catalog.ApiKey, error) {
	k.ID = ""
	k.TenantID = tenantID
	return s.Repo.CreateApiKey(ctx, k)
}
func (s *CatalogService) RotateApiKey(ctx context.Context, tenantID, id string) (catalog.ApiKey, error) {
	k, err := s.Repo.GetApiKey(ctx, tenantID, id)
	if err != nil {
		return catalog.ApiKey{}, err
	}
	prefix, secret, hash := newAPIKeySecret()
	if err := s.Repo.UpdateApiKeySecret(ctx, tenantID, id, prefix, hash); err != nil {
		return catalog.ApiKey{}, err
	}
	k.Prefix = prefix
	k.Secret = secret
	k.Status = "active"
	return k, nil
}
func (s *CatalogService) RevokeApiKey(ctx context.Context, tenantID, id string) (catalog.ApiKey, error) {
	k, err := s.Repo.GetApiKey(ctx, tenantID, id)
	if err != nil {
		return catalog.ApiKey{}, err
	}
	k.Status = "revoked"
	return s.Repo.UpdateApiKey(ctx, k)
}

func (s *CatalogService) CreateFeatureFlag(ctx context.Context, tenantID string, f catalog.FeatureFlag) (catalog.FeatureFlag, error) {
	f.ID = ""
	f.TenantID = tenantID
	return s.Repo.CreateFeatureFlag(ctx, f)
}
func (s *CatalogService) UpdateFeatureFlag(ctx context.Context, tenantID string, f catalog.FeatureFlag) (catalog.FeatureFlag, error) {
	f.TenantID = tenantID
	return s.Repo.UpdateFeatureFlag(ctx, f)
}
func (s *CatalogService) DeleteFeatureFlag(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteFeatureFlag(ctx, tenantID, id)
}

func (s *CatalogService) CreateGdprRequest(ctx context.Context, tenantID string, g catalog.GdprRequest) (catalog.GdprRequest, error) {
	g.ID = ""
	g.TenantID = tenantID
	return s.Repo.CreateGdprRequest(ctx, g)
}

func (s *CatalogService) CreateSsoConnection(ctx context.Context, tenantID string, conn catalog.SsoConnection) (catalog.SsoConnection, error) {
	conn.ID = ""
	conn.TenantID = tenantID
	out, err := s.Repo.CreateSsoConnection(ctx, conn)
	if err != nil {
		return out, err
	}
	out.ClientSecret = ""
	return out, nil
}
func (s *CatalogService) UpdateSsoConnection(ctx context.Context, tenantID string, conn catalog.SsoConnection) (catalog.SsoConnection, error) {
	conn.TenantID = tenantID
	return s.Repo.UpdateSsoConnection(ctx, conn)
}
func (s *CatalogService) DeleteSsoConnection(ctx context.Context, tenantID, id string) error {
	return s.Repo.DeleteSsoConnection(ctx, tenantID, id)
}

func (s *CatalogService) RotateScimToken(ctx context.Context, tenantID, id, scimBaseURL string) (catalog.SsoConnection, error) {
	return s.Repo.RotateScimToken(ctx, tenantID, id, scimBaseURL)
}

// TestSsoConnection probes IdP metadata (OIDC discovery or SAML metadata URL).
func (s *CatalogService) TestSsoConnection(ctx context.Context, tenantID, id string) (map[string]any, error) {
	conn, err := s.Repo.GetSsoConnection(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	metaURL := strings.TrimSpace(conn.MetadataURL)
	proto := strings.ToLower(strings.TrimSpace(conn.Protocol))
	if metaURL == "" && conn.Domain != "" {
		if proto == "saml" {
			metaURL = "https://" + conn.Domain + "/saml/metadata"
		} else {
			metaURL = "https://" + conn.Domain + "/.well-known/openid-configuration"
		}
	}
	if metaURL == "" {
		return map[string]any{
			"success": false,
			"error":   "Set metadataUrl (or domain) so Ostoul can reach IdP discovery/metadata.",
		}, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return map[string]any{"success": false, "error": err.Error(), "metadataUrl": metaURL}, nil
	}
	req.Header.Set("Accept", "application/json, application/samlmetadata+xml, application/xml, text/xml, */*")
	client := &http.Client{Timeout: 8 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return map[string]any{"success": false, "error": err.Error(), "metadataUrl": metaURL}, nil
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return map[string]any{
			"success":     false,
			"error":       fmt.Sprintf("IdP returned HTTP %d", res.StatusCode),
			"metadataUrl": metaURL,
		}, nil
	}
	out := map[string]any{
		"success":     true,
		"metadataUrl": metaURL,
		"protocol":    proto,
		"statusCode":  res.StatusCode,
	}
	if proto != "saml" {
		var disc map[string]any
		if json.Unmarshal(body, &disc) == nil {
			if iss, ok := disc["issuer"].(string); ok {
				out["issuer"] = iss
			}
			if ep, ok := disc["authorization_endpoint"].(string); ok {
				out["authorizationEndpoint"] = ep
			}
		}
	} else if bytes.Contains(body, []byte("EntityDescriptor")) || bytes.Contains(body, []byte("entityID")) {
		out["samlMetadata"] = true
	}
	return out, nil
}

// SyncSsoConnection reconciles local users whose email matches the connection domain into org_users.
func (s *CatalogService) SyncSsoConnection(ctx context.Context, tenantID, id string) (map[string]any, error) {
	conn, err := s.Repo.GetSsoConnection(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	test, _ := s.TestSsoConnection(ctx, tenantID, id)
	domain := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(conn.Domain)), "@")
	imported := 0
	if domain != "" {
		n, err := s.Repo.SyncOrgUsersFromEmailDomain(ctx, tenantID, domain)
		if err != nil {
			return nil, err
		}
		imported = n
	}
	conn.LastSync = time.Now().UTC().Format(time.RFC3339)
	if _, err := s.Repo.UpdateSsoConnection(ctx, conn); err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("Reconciled %d user(s) for @%s", imported, domain)
	if domain == "" {
		msg = "No domain configured — updated lastSync only"
	}
	if test != nil {
		if ok, _ := test["success"].(bool); !ok {
			msg += "; IdP metadata probe failed (see test)"
		}
	}
	return map[string]any{
		"connection": conn,
		"imported":   imported,
		"test":       test,
		"message":    msg,
		"scim":       conn.ScimBaseURL != "",
	}, nil
}

func (r *CatalogRepo) SyncOrgUsersFromEmailDomain(ctx context.Context, tenantID, domain string) (int, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, name, email FROM users
		WHERE status='active' AND lower(email) LIKE '%' || $1`, "@"+strings.ToLower(domain))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	now := time.Now().UTC().Format(time.RFC3339)
	for rows.Next() {
		var userID, name, email string
		if err := rows.Scan(&userID, &name, &email); err != nil {
			return n, err
		}
		role := "Viewer"
		_ = r.Pool.QueryRow(ctx, `
			SELECT role FROM tenant_memberships WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID).Scan(&role)
		_, err = r.Pool.Exec(ctx, `
			INSERT INTO org_users (id, tenant_id, name, email, role, status, mfa, last_active)
			VALUES ($1,$2,$3,$4,$5,'active',false,$6)
			ON CONFLICT (tenant_id, email) DO UPDATE
			SET name = EXCLUDED.name, role = EXCLUDED.role, last_active = EXCLUDED.last_active`,
			ids.New("usr"), tenantID, name, email, role, now)
		if err != nil {
			continue
		}
		n++
	}
	return n, rows.Err()
}

func (r *CatalogRepo) ListDriverMessages(ctx context.Context, tenantID, driverID string) ([]catalog.DriverMessage, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, driver_id, body, channel, status, created_by, created_at,
			COALESCE(job_id,''), COALESCE(direction,'to_driver'), read_at
		FROM driver_messages
		WHERE tenant_id=$1 AND driver_id=$2
		ORDER BY created_at DESC
		LIMIT 100`, tenantID, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []catalog.DriverMessage
	for rows.Next() {
		var m catalog.DriverMessage
		var created time.Time
		var readAt *time.Time
		if err := rows.Scan(&m.ID, &m.TenantID, &m.DriverID, &m.Body, &m.Channel, &m.Status, &m.CreatedBy, &created,
			&m.JobID, &m.Direction, &readAt); err != nil {
			return nil, err
		}
		m.CreatedAt = created.UTC().Format(time.RFC3339)
		if readAt != nil {
			m.ReadAt = readAt.UTC().Format(time.RFC3339)
		}
		out = append(out, m)
	}
	if out == nil {
		out = []catalog.DriverMessage{}
	}
	return out, rows.Err()
}

func (r *CatalogRepo) CreateDriverMessage(ctx context.Context, m catalog.DriverMessage) (catalog.DriverMessage, error) {
	if m.ID == "" {
		m.ID = ids.New("dmsg")
	}
	if m.Channel == "" {
		m.Channel = "log"
	}
	if m.Status == "" {
		m.Status = "recorded"
	}
	if m.Direction == "" {
		m.Direction = "to_driver"
	}
	now := time.Now().UTC()
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO driver_messages (id, tenant_id, driver_id, body, channel, status, created_by, created_at, job_id, direction)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		m.ID, m.TenantID, m.DriverID, m.Body, m.Channel, m.Status, m.CreatedBy, now, m.JobID, m.Direction)
	if err != nil {
		return catalog.DriverMessage{}, err
	}
	m.CreatedAt = now.Format(time.RFC3339)
	return m, nil
}

func (s *CatalogService) SetOtaDeviceState(ctx context.Context, tenantID, campaignID, deviceID, state, message string) error {
	return s.Repo.SetOtaDeviceState(ctx, tenantID, campaignID, deviceID, state, message)
}

func (s *CatalogService) ListDriverMessages(ctx context.Context, tenantID, driverID string) ([]catalog.DriverMessage, error) {
	return s.Repo.ListDriverMessages(ctx, tenantID, driverID)
}

func (s *CatalogService) CreateDriverMessage(ctx context.Context, tenantID string, m catalog.DriverMessage) (catalog.DriverMessage, error) {
	m.TenantID = tenantID
	if m.Channel == "sms" {
		m.Status = "failed"
		driver, err := s.Repo.GetDriver(ctx, tenantID, m.DriverID)
		if err != nil {
			return catalog.DriverMessage{}, err
		}
		switch {
		case s.SMS == nil:
			// Persist failed — never silent "recorded" when SMS was requested.
		case strings.TrimSpace(driver.Phone) == "":
			// no phone
		default:
			if err := s.SMS.SendSMS(ctx, driver.Phone, m.Body); err == nil {
				m.Status = "sent"
			}
		}
	}
	return s.Repo.CreateDriverMessage(ctx, m)
}

func (s *CatalogService) MarkDriverMessageRead(ctx context.Context, tenantID, messageID string) error {
	return s.Repo.MarkDriverMessageRead(ctx, tenantID, messageID)
}

func (r *CatalogRepo) MarkDriverMessageRead(ctx context.Context, tenantID, messageID string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE driver_messages SET read_at=now()
		WHERE id=$1 AND tenant_id=$2 AND read_at IS NULL`, messageID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var n int
		_ = r.Pool.QueryRow(ctx, `SELECT count(*) FROM driver_messages WHERE id=$1 AND tenant_id=$2`, messageID, tenantID).Scan(&n)
		if n == 0 {
			return apperr.NotFound("message")
		}
	}
	return nil
}

func (s *CatalogService) ListAlertRules(ctx context.Context, tenantID string) ([]catalog.AlertRule, error) {
	return s.Repo.ListAlertRules(ctx, tenantID)
}
func (s *CatalogService) CreateAlertRule(ctx context.Context, tenantID string, rule catalog.AlertRule) (catalog.AlertRule, error) {
	if err := catalog.ValidateAlertRuleType(rule.RuleType); err != nil {
		return catalog.AlertRule{}, err
	}
	rule.ID = ""
	rule.TenantID = tenantID
	out, err := s.Repo.CreateAlertRule(ctx, rule)
	if err != nil {
		return catalog.AlertRule{}, err
	}
	s.publishAlertRulesChanged(ctx, tenantID, out.ID, "created")
	return out, nil
}
func (s *CatalogService) UpdateAlertRule(ctx context.Context, tenantID string, rule catalog.AlertRule) (catalog.AlertRule, error) {
	if err := catalog.ValidateAlertRuleType(rule.RuleType); err != nil {
		return catalog.AlertRule{}, err
	}
	rule.TenantID = tenantID
	out, err := s.Repo.UpdateAlertRule(ctx, rule)
	if err != nil {
		return catalog.AlertRule{}, err
	}
	s.publishAlertRulesChanged(ctx, tenantID, out.ID, "updated")
	return out, nil
}
func (s *CatalogService) DeleteAlertRule(ctx context.Context, tenantID, id string) error {
	if err := s.Repo.DeleteAlertRule(ctx, tenantID, id); err != nil {
		return err
	}
	s.publishAlertRulesChanged(ctx, tenantID, id, "deleted")
	return nil
}

func (s *CatalogService) publishAlertRulesChanged(ctx context.Context, tenantID, ruleID, action string) {
	if s == nil || s.Bus == nil || tenantID == "" {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: eventbus.TypeAlertRulesChanged, TenantID: tenantID,
		OccurredAt: time.Now().UTC(),
		IdempotencyKey: fmt.Sprintf("alert.rules_changed:%s:%s:%s:%d", tenantID, ruleID, action, time.Now().UnixNano()),
		Producer:       "catalog",
		Payload:        map[string]any{"ruleId": ruleID, "action": action},
	})
}
