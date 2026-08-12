package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/internal/inventory"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service persists hardware stock items and SIMs at tenant sites.
type Service struct {
	Pool    *pgxpool.Pool
	Devices devices.Service
}

func (s *Service) CreateItem(ctx context.Context, tenantID string, in inventory.CreateItemInput) (inventory.Item, error) {
	siteID := strings.TrimSpace(in.SiteID)
	if siteID == "" {
		return inventory.Item{}, apperr.Validation("siteId required", apperr.FieldIssue{Field: "siteId", Issue: "required"})
	}
	if err := s.requireSite(ctx, tenantID, siteID); err != nil {
		return inventory.Item{}, err
	}
	deviceID, err := s.resolveItemDeviceID(ctx, tenantID, in)
	if err != nil {
		return inventory.Item{}, err
	}
	simID := strings.TrimSpace(in.SimID)
	if simID != "" {
		if _, err := s.loadSIM(ctx, tenantID, simID); err != nil {
			return inventory.Item{}, err
		}
	}
	now := time.Now().UTC()
	it := inventory.Item{
		ID: ids.New("hwi"), TenantID: tenantID, SiteID: siteID,
		SKU: strings.TrimSpace(in.SKU), Model: strings.TrimSpace(in.Model),
		Serial: strings.TrimSpace(in.Serial), IMEI: strings.TrimSpace(in.IMEI),
		Status: inventory.StatusInStock, DeviceID: deviceID, SimID: simID,
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO hardware_stock_items (
			id, tenant_id, site_id, sku, model, serial, imei, status,
			device_id, sim_id, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),NULLIF($10,''),$11,$12,$13)`,
		it.ID, tenantID, siteID, it.SKU, it.Model, it.Serial, it.IMEI, it.Status,
		deviceID, simID, it.Notes, now, now,
	)
	if err != nil {
		return inventory.Item{}, uniqueErr(err, "hardware stock item")
	}
	return it, nil
}

// resolveItemDeviceID links an existing device or provisions one from IMEI/serial.
func (s *Service) resolveItemDeviceID(ctx context.Context, tenantID string, in inventory.CreateItemInput) (string, error) {
	deviceID := strings.TrimSpace(in.DeviceID)
	if deviceID != "" {
		if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
			return "", err
		}
		return deviceID, nil
	}
	imei := strings.TrimSpace(in.IMEI)
	serial := strings.TrimSpace(in.Serial)
	if imei == "" {
		return "", apperr.Validation("imei required when deviceId is omitted", apperr.FieldIssue{Field: "imei", Issue: "required"})
	}
	if serial == "" {
		return "", apperr.Validation("serial required when deviceId is omitted", apperr.FieldIssue{Field: "serial", Issue: "required"})
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = strings.TrimSpace(in.SKU)
	}
	if model == "" {
		return "", apperr.Validation("model required when deviceId is omitted", apperr.FieldIssue{Field: "model", Issue: "required"})
	}
	if s.Devices == nil {
		return "", apperr.Unavailable("devices service unavailable")
	}
	existing, err := s.Devices.GetByIMEI(ctx, tenantID, imei)
	if err == nil {
		return existing.ID, nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) && ae.Code != apperr.CodeNotFound {
		return "", err
	}
	if err != nil && ae == nil {
		return "", err
	}
	d, err := s.Devices.Provision(ctx, tenantID, imei, serial, model)
	if err != nil {
		return "", err
	}
	return d.ID, nil
}

func (s *Service) GetItem(ctx context.Context, tenantID, id string) (inventory.Item, error) {
	return s.loadItem(ctx, tenantID, id)
}

func (s *Service) ListItems(ctx context.Context, tenantID string, f inventory.ItemListFilter) ([]inventory.Item, error) {
	limit := clamp(f.Limit)
	q := `
		SELECT id, tenant_id, site_id, sku, model, serial, imei, status,
		       COALESCE(device_id,''), COALESCE(vehicle_id,''), COALESCE(sim_id,''),
		       reserved_for, notes, created_at, updated_at
		FROM hardware_stock_items WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	if f.SiteID != "" {
		q += fmt.Sprintf(` AND site_id=$%d`, n)
		args = append(args, f.SiteID)
		n++
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]inventory.Item, 0)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Service) PatchItem(ctx context.Context, tenantID, id string, in inventory.PatchItemInput) (inventory.Item, error) {
	it, err := s.loadItem(ctx, tenantID, id)
	if err != nil {
		return inventory.Item{}, err
	}
	if it.Status == inventory.StatusRetired {
		return inventory.Item{}, apperr.Validation("retired items cannot be patched")
	}
	if in.SiteID != nil {
		siteID := strings.TrimSpace(*in.SiteID)
		if err := s.requireSite(ctx, tenantID, siteID); err != nil {
			return inventory.Item{}, err
		}
		it.SiteID = siteID
	}
	if in.SKU != nil {
		it.SKU = strings.TrimSpace(*in.SKU)
	}
	if in.Model != nil {
		it.Model = strings.TrimSpace(*in.Model)
	}
	if in.Serial != nil {
		it.Serial = strings.TrimSpace(*in.Serial)
	}
	if in.IMEI != nil {
		it.IMEI = strings.TrimSpace(*in.IMEI)
	}
	if in.DeviceID != nil {
		deviceID := strings.TrimSpace(*in.DeviceID)
		if deviceID != "" {
			if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
				return inventory.Item{}, err
			}
		}
		it.DeviceID = deviceID
	}
	if in.SimID != nil {
		simID := strings.TrimSpace(*in.SimID)
		if simID != "" {
			if _, err := s.loadSIM(ctx, tenantID, simID); err != nil {
				return inventory.Item{}, err
			}
		}
		it.SimID = simID
	}
	if in.Notes != nil {
		it.Notes = strings.TrimSpace(*in.Notes)
	}
	it.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_items SET site_id=$1, sku=$2, model=$3, serial=$4, imei=$5,
			device_id=NULLIF($6,''), sim_id=NULLIF($7,''), notes=$8, updated_at=$9
		WHERE id=$10 AND tenant_id=$11`,
		it.SiteID, it.SKU, it.Model, it.Serial, it.IMEI, it.DeviceID, it.SimID, it.Notes, it.UpdatedAt, id, tenantID,
	)
	if err != nil {
		return inventory.Item{}, uniqueErr(err, "hardware stock item")
	}
	return it, nil
}

func (s *Service) ReserveItem(ctx context.Context, tenantID, id string, in inventory.ReserveInput) (inventory.Item, error) {
	it, err := s.loadItem(ctx, tenantID, id)
	if err != nil {
		return inventory.Item{}, err
	}
	if it.Status != inventory.StatusInStock && it.Status != inventory.StatusReturned {
		return inventory.Item{}, apperr.Validation(fmt.Sprintf("cannot reserve from status %s", it.Status))
	}
	it.Status = inventory.StatusReserved
	it.ReservedFor = strings.TrimSpace(in.ReservedFor)
	it.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_items SET status=$1, reserved_for=$2, updated_at=$3
		WHERE id=$4 AND tenant_id=$5`,
		it.Status, it.ReservedFor, it.UpdatedAt, id, tenantID,
	)
	return it, err
}

func (s *Service) AssignItem(ctx context.Context, tenantID, id, actorID string, in inventory.AssignItemInput) (inventory.Item, error) {
	it, err := s.loadItem(ctx, tenantID, id)
	if err != nil {
		return inventory.Item{}, err
	}
	if it.Status != inventory.StatusInStock && it.Status != inventory.StatusReserved && it.Status != inventory.StatusReturned {
		return inventory.Item{}, apperr.Validation(fmt.Sprintf("cannot assign from status %s", it.Status))
	}
	vehicleID := strings.TrimSpace(in.VehicleID)
	if vehicleID == "" {
		return inventory.Item{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	if err := s.requireVehicle(ctx, tenantID, vehicleID); err != nil {
		return inventory.Item{}, err
	}
	deviceID := strings.TrimSpace(in.DeviceID)
	if deviceID == "" {
		deviceID = it.DeviceID
	}
	if deviceID == "" {
		return inventory.Item{}, apperr.Validation("deviceId required (link item to a device or pass deviceId)", apperr.FieldIssue{Field: "deviceId", Issue: "required"})
	}
	if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
		return inventory.Item{}, err
	}
	if s.Devices != nil {
		if _, err := s.Devices.Assign(ctx, tenantID, deviceID, vehicleID, actorID, "hardware_stock.assign"); err != nil {
			return inventory.Item{}, err
		}
	}
	it.Status = inventory.StatusAssigned
	it.DeviceID = deviceID
	it.VehicleID = vehicleID
	it.ReservedFor = ""
	it.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_items SET status=$1, device_id=$2, vehicle_id=$3, reserved_for='', updated_at=$4
		WHERE id=$5 AND tenant_id=$6`,
		it.Status, deviceID, vehicleID, it.UpdatedAt, id, tenantID,
	)
	return it, err
}

func (s *Service) ReturnItem(ctx context.Context, tenantID, id string) (inventory.Item, error) {
	it, err := s.loadItem(ctx, tenantID, id)
	if err != nil {
		return inventory.Item{}, err
	}
	if it.Status != inventory.StatusAssigned && it.Status != inventory.StatusReserved {
		return inventory.Item{}, apperr.Validation(fmt.Sprintf("cannot return from status %s", it.Status))
	}
	if it.Status == inventory.StatusAssigned && it.DeviceID != "" && s.Devices != nil {
		_, _ = s.Devices.Unassign(ctx, tenantID, it.DeviceID, "", "hardware_stock.return")
	}
	it.Status = inventory.StatusInStock
	it.VehicleID = ""
	it.ReservedFor = ""
	it.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_items SET status=$1, vehicle_id=NULL, reserved_for='', updated_at=$2
		WHERE id=$3 AND tenant_id=$4`,
		it.Status, it.UpdatedAt, id, tenantID,
	)
	return it, err
}

func (s *Service) RetireItem(ctx context.Context, tenantID, id string) (inventory.Item, error) {
	it, err := s.loadItem(ctx, tenantID, id)
	if err != nil {
		return inventory.Item{}, err
	}
	if it.Status == inventory.StatusRetired {
		return it, nil
	}
	if it.Status == inventory.StatusAssigned && it.DeviceID != "" && s.Devices != nil {
		_, _ = s.Devices.Unassign(ctx, tenantID, it.DeviceID, "", "hardware_stock.retire")
	}
	it.Status = inventory.StatusRetired
	it.VehicleID = ""
	it.ReservedFor = ""
	it.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_items SET status=$1, vehicle_id=NULL, reserved_for='', updated_at=$2
		WHERE id=$3 AND tenant_id=$4`,
		it.Status, it.UpdatedAt, id, tenantID,
	)
	return it, err
}

func (s *Service) CreateSIM(ctx context.Context, tenantID string, in inventory.CreateSIMInput) (inventory.SIM, error) {
	siteID := strings.TrimSpace(in.SiteID)
	iccid := strings.TrimSpace(in.ICCID)
	if siteID == "" {
		return inventory.SIM{}, apperr.Validation("siteId required", apperr.FieldIssue{Field: "siteId", Issue: "required"})
	}
	if iccid == "" {
		return inventory.SIM{}, apperr.Validation("iccid required", apperr.FieldIssue{Field: "iccid", Issue: "required"})
	}
	if err := s.requireSite(ctx, tenantID, siteID); err != nil {
		return inventory.SIM{}, err
	}
	itemID := strings.TrimSpace(in.ItemID)
	if itemID != "" {
		if _, err := s.loadItem(ctx, tenantID, itemID); err != nil {
			return inventory.SIM{}, err
		}
	}
	deviceID := strings.TrimSpace(in.DeviceID)
	if deviceID != "" {
		if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
			return inventory.SIM{}, err
		}
	}
	now := time.Now().UTC()
	sim := inventory.SIM{
		ID: ids.New("hws"), TenantID: tenantID, SiteID: siteID, ICCID: iccid,
		MSISDN: strings.TrimSpace(in.MSISDN), Carrier: strings.TrimSpace(in.Carrier),
		Status: inventory.StatusInStock, ItemID: itemID, DeviceID: deviceID,
		Notes: strings.TrimSpace(in.Notes), CreatedAt: now, UpdatedAt: now,
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO hardware_stock_sims (
			id, tenant_id, site_id, iccid, msisdn, carrier, status,
			item_id, device_id, notes, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''),$10,$11,$12)`,
		sim.ID, tenantID, siteID, sim.ICCID, sim.MSISDN, sim.Carrier, sim.Status,
		itemID, deviceID, sim.Notes, now, now,
	)
	if err != nil {
		return inventory.SIM{}, uniqueErr(err, "sim")
	}
	return sim, nil
}

func (s *Service) GetSIM(ctx context.Context, tenantID, id string) (inventory.SIM, error) {
	return s.loadSIM(ctx, tenantID, id)
}

func (s *Service) ListSIMs(ctx context.Context, tenantID string, f inventory.SIMListFilter) ([]inventory.SIM, error) {
	limit := clamp(f.Limit)
	q := `
		SELECT id, tenant_id, site_id, iccid, msisdn, carrier, status,
		       COALESCE(item_id,''), COALESCE(device_id,''), reserved_for, notes, created_at, updated_at
		FROM hardware_stock_sims WHERE tenant_id=$1`
	args := []any{tenantID}
	n := 2
	if f.Status != "" {
		q += fmt.Sprintf(` AND status=$%d`, n)
		args = append(args, f.Status)
		n++
	}
	if f.SiteID != "" {
		q += fmt.Sprintf(` AND site_id=$%d`, n)
		args = append(args, f.SiteID)
		n++
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, n)
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]inventory.SIM, 0)
	for rows.Next() {
		sim, err := scanSIM(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sim)
	}
	return out, rows.Err()
}

func (s *Service) PatchSIM(ctx context.Context, tenantID, id string, in inventory.PatchSIMInput) (inventory.SIM, error) {
	sim, err := s.loadSIM(ctx, tenantID, id)
	if err != nil {
		return inventory.SIM{}, err
	}
	if sim.Status == inventory.StatusRetired {
		return inventory.SIM{}, apperr.Validation("retired SIMs cannot be patched")
	}
	if in.SiteID != nil {
		siteID := strings.TrimSpace(*in.SiteID)
		if err := s.requireSite(ctx, tenantID, siteID); err != nil {
			return inventory.SIM{}, err
		}
		sim.SiteID = siteID
	}
	if in.MSISDN != nil {
		sim.MSISDN = strings.TrimSpace(*in.MSISDN)
	}
	if in.Carrier != nil {
		sim.Carrier = strings.TrimSpace(*in.Carrier)
	}
	if in.ItemID != nil {
		itemID := strings.TrimSpace(*in.ItemID)
		if itemID != "" {
			if _, err := s.loadItem(ctx, tenantID, itemID); err != nil {
				return inventory.SIM{}, err
			}
		}
		sim.ItemID = itemID
	}
	if in.DeviceID != nil {
		deviceID := strings.TrimSpace(*in.DeviceID)
		if deviceID != "" {
			if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
				return inventory.SIM{}, err
			}
		}
		sim.DeviceID = deviceID
	}
	if in.Notes != nil {
		sim.Notes = strings.TrimSpace(*in.Notes)
	}
	sim.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_sims SET site_id=$1, msisdn=$2, carrier=$3,
			item_id=NULLIF($4,''), device_id=NULLIF($5,''), notes=$6, updated_at=$7
		WHERE id=$8 AND tenant_id=$9`,
		sim.SiteID, sim.MSISDN, sim.Carrier, sim.ItemID, sim.DeviceID, sim.Notes, sim.UpdatedAt, id, tenantID,
	)
	return sim, err
}

func (s *Service) ReserveSIM(ctx context.Context, tenantID, id string, in inventory.ReserveInput) (inventory.SIM, error) {
	sim, err := s.loadSIM(ctx, tenantID, id)
	if err != nil {
		return inventory.SIM{}, err
	}
	if sim.Status != inventory.StatusInStock && sim.Status != inventory.StatusReturned {
		return inventory.SIM{}, apperr.Validation(fmt.Sprintf("cannot reserve from status %s", sim.Status))
	}
	sim.Status = inventory.StatusReserved
	sim.ReservedFor = strings.TrimSpace(in.ReservedFor)
	sim.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_sims SET status=$1, reserved_for=$2, updated_at=$3
		WHERE id=$4 AND tenant_id=$5`,
		sim.Status, sim.ReservedFor, sim.UpdatedAt, id, tenantID,
	)
	return sim, err
}

func (s *Service) AssignSIM(ctx context.Context, tenantID, id string, in inventory.AssignSIMInput) (inventory.SIM, error) {
	sim, err := s.loadSIM(ctx, tenantID, id)
	if err != nil {
		return inventory.SIM{}, err
	}
	if sim.Status != inventory.StatusInStock && sim.Status != inventory.StatusReserved && sim.Status != inventory.StatusReturned {
		return inventory.SIM{}, apperr.Validation(fmt.Sprintf("cannot assign from status %s", sim.Status))
	}
	itemID := strings.TrimSpace(in.ItemID)
	deviceID := strings.TrimSpace(in.DeviceID)
	if itemID == "" && deviceID == "" {
		return inventory.SIM{}, apperr.Validation("itemId or deviceId required")
	}
	if itemID != "" {
		if _, err := s.loadItem(ctx, tenantID, itemID); err != nil {
			return inventory.SIM{}, err
		}
	}
	if deviceID != "" {
		if err := s.requireDevice(ctx, tenantID, deviceID); err != nil {
			return inventory.SIM{}, err
		}
	}
	sim.Status = inventory.StatusAssigned
	sim.ItemID = itemID
	sim.DeviceID = deviceID
	sim.ReservedFor = ""
	sim.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_sims SET status=$1, item_id=NULLIF($2,''), device_id=NULLIF($3,''), reserved_for='', updated_at=$4
		WHERE id=$5 AND tenant_id=$6`,
		sim.Status, itemID, deviceID, sim.UpdatedAt, id, tenantID,
	)
	if err != nil {
		return inventory.SIM{}, err
	}
	if itemID != "" {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE hardware_stock_items SET sim_id=$1, updated_at=$2 WHERE id=$3 AND tenant_id=$4`,
			id, sim.UpdatedAt, itemID, tenantID,
		)
	}
	return sim, nil
}

func (s *Service) ReturnSIM(ctx context.Context, tenantID, id string) (inventory.SIM, error) {
	sim, err := s.loadSIM(ctx, tenantID, id)
	if err != nil {
		return inventory.SIM{}, err
	}
	if sim.Status != inventory.StatusAssigned && sim.Status != inventory.StatusReserved {
		return inventory.SIM{}, apperr.Validation(fmt.Sprintf("cannot return from status %s", sim.Status))
	}
	if sim.ItemID != "" {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE hardware_stock_items SET sim_id=NULL, updated_at=now() WHERE id=$1 AND tenant_id=$2 AND sim_id=$3`,
			sim.ItemID, tenantID, id,
		)
	}
	sim.Status = inventory.StatusInStock
	sim.ItemID = ""
	sim.DeviceID = ""
	sim.ReservedFor = ""
	sim.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_sims SET status=$1, item_id=NULL, device_id=NULL, reserved_for='', updated_at=$2
		WHERE id=$3 AND tenant_id=$4`,
		sim.Status, sim.UpdatedAt, id, tenantID,
	)
	return sim, err
}

func (s *Service) RetireSIM(ctx context.Context, tenantID, id string) (inventory.SIM, error) {
	sim, err := s.loadSIM(ctx, tenantID, id)
	if err != nil {
		return inventory.SIM{}, err
	}
	if sim.Status == inventory.StatusRetired {
		return sim, nil
	}
	if sim.ItemID != "" {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE hardware_stock_items SET sim_id=NULL, updated_at=now() WHERE id=$1 AND tenant_id=$2 AND sim_id=$3`,
			sim.ItemID, tenantID, id,
		)
	}
	sim.Status = inventory.StatusRetired
	sim.ItemID = ""
	sim.DeviceID = ""
	sim.ReservedFor = ""
	sim.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE hardware_stock_sims SET status=$1, item_id=NULL, device_id=NULL, reserved_for='', updated_at=$2
		WHERE id=$3 AND tenant_id=$4`,
		sim.Status, sim.UpdatedAt, id, tenantID,
	)
	return sim, err
}

func (s *Service) StockSummary(ctx context.Context, tenantID string) ([]inventory.StockBucket, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT i.site_id, si.name, 'item', i.status, COUNT(*)::int
		FROM hardware_stock_items i
		JOIN sites si ON si.id = i.site_id AND si.tenant_id = i.tenant_id
		WHERE i.tenant_id=$1
		GROUP BY i.site_id, si.name, i.status
		UNION ALL
		SELECT s.site_id, si.name, 'sim', s.status, COUNT(*)::int
		FROM hardware_stock_sims s
		JOIN sites si ON si.id = s.site_id AND si.tenant_id = s.tenant_id
		WHERE s.tenant_id=$1
		GROUP BY s.site_id, si.name, s.status
		ORDER BY 2, 3, 4`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]inventory.StockBucket, 0)
	for rows.Next() {
		var b inventory.StockBucket
		if err := rows.Scan(&b.SiteID, &b.SiteName, &b.Kind, &b.Status, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) loadItem(ctx context.Context, tenantID, id string) (inventory.Item, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, site_id, sku, model, serial, imei, status,
		       COALESCE(device_id,''), COALESCE(vehicle_id,''), COALESCE(sim_id,''),
		       reserved_for, notes, created_at, updated_at
		FROM hardware_stock_items WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	it, err := scanItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return inventory.Item{}, apperr.NotFound("hardware stock item")
	}
	return it, err
}

func (s *Service) loadSIM(ctx context.Context, tenantID, id string) (inventory.SIM, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, site_id, iccid, msisdn, carrier, status,
		       COALESCE(item_id,''), COALESCE(device_id,''), reserved_for, notes, created_at, updated_at
		FROM hardware_stock_sims WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	sim, err := scanSIM(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return inventory.SIM{}, apperr.NotFound("sim")
	}
	return sim, err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanItem(row scannable) (inventory.Item, error) {
	var it inventory.Item
	err := row.Scan(
		&it.ID, &it.TenantID, &it.SiteID, &it.SKU, &it.Model, &it.Serial, &it.IMEI, &it.Status,
		&it.DeviceID, &it.VehicleID, &it.SimID, &it.ReservedFor, &it.Notes, &it.CreatedAt, &it.UpdatedAt,
	)
	return it, err
}

func scanSIM(row scannable) (inventory.SIM, error) {
	var sim inventory.SIM
	err := row.Scan(
		&sim.ID, &sim.TenantID, &sim.SiteID, &sim.ICCID, &sim.MSISDN, &sim.Carrier, &sim.Status,
		&sim.ItemID, &sim.DeviceID, &sim.ReservedFor, &sim.Notes, &sim.CreatedAt, &sim.UpdatedAt,
	)
	return sim, err
}

func (s *Service) requireDevice(ctx context.Context, tenantID, id string) error {
	if s.Devices == nil {
		var n int
		err := s.Pool.QueryRow(ctx, `SELECT 1 FROM devices WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("device")
		}
		return err
	}
	_, err := s.Devices.Get(ctx, tenantID, id)
	return err
}

func (s *Service) requireVehicle(ctx context.Context, tenantID, id string) error {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("vehicle")
	}
	return err
}

func (s *Service) requireSite(ctx context.Context, tenantID, id string) error {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT 1 FROM sites WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("site")
	}
	return err
}

func uniqueErr(err error, kind string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperr.Conflict(kind + " already exists")
	}
	return err
}

func clamp(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}
