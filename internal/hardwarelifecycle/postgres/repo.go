package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/hardwarelifecycle"
	"github.com/ostoul/ostoul-api/internal/inventory"
	"github.com/ostoul/ostoul-api/internal/installations"
	"github.com/ostoul/ostoul-api/internal/warranty"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Service implements hardwarelifecycle.Service.
type Service struct {
	Pool *pgxpool.Pool
}

func (s *Service) Summary(ctx context.Context, tenantID string, opts hardwarelifecycle.SummaryOpts) (hardwarelifecycle.Summary, error) {
	days := hardwarelifecycle.NormalizeDays(opts.Days)
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -days)
	out := hardwarelifecycle.Summary{
		Days:    days,
		AsOf:    now,
		Honesty: hardwarelifecycle.SummaryHonesty,
		SIMAlerts: hardwarelifecycle.SIMAlertCounts{
			ByKind: map[string]int{},
		},
		TopFailedInstalls: make([]hardwarelifecycle.FailedInstallRow, 0),
	}
	if err := s.fillStockRollup(ctx, tenantID, &out.Stock); err != nil {
		return hardwarelifecycle.Summary{}, err
	}
	if err := s.fillFleetRollup(ctx, tenantID, &out.Fleet); err != nil {
		return hardwarelifecycle.Summary{}, err
	}
	if opts.IncludeInstalls {
		inst, err := s.installRollup(ctx, tenantID, since)
		if err != nil {
			return hardwarelifecycle.Summary{}, err
		}
		out.Installs = &inst
		failed, err := s.topFailedInstalls(ctx, tenantID, since)
		if err != nil {
			return hardwarelifecycle.Summary{}, err
		}
		out.TopFailedInstalls = failed
	}
	if opts.IncludeWarranty {
		rma, err := s.rmaRollup(ctx, tenantID, since)
		if err != nil {
			return hardwarelifecycle.Summary{}, err
		}
		out.RMA = &rma
		war, err := s.warrantyRollup(ctx, tenantID)
		if err != nil {
			return hardwarelifecycle.Summary{}, err
		}
		out.Warranty = &war
	}
	alerts, err := s.SIMAlerts(ctx, tenantID, "", hardwarelifecycle.DefaultSIMAgingDays)
	if err != nil {
		return hardwarelifecycle.Summary{}, err
	}
	for _, a := range alerts {
		out.SIMAlerts.Total++
		out.SIMAlerts.ByKind[a.Kind]++
	}
	return out, nil
}

func (s *Service) fillStockRollup(ctx context.Context, tenantID string, out *hardwarelifecycle.StockRollup) error {
	rows, err := s.Pool.Query(ctx, `
		SELECT status, COUNT(*)::int FROM hardware_stock_items
		WHERE tenant_id=$1 GROUP BY status ORDER BY status`, tenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out.ItemsByStatus = make([]hardwarelifecycle.StatusCount, 0)
	for rows.Next() {
		var sc hardwarelifecycle.StatusCount
		if err := rows.Scan(&sc.Status, &sc.Count); err != nil {
			return err
		}
		out.ItemsByStatus = append(out.ItemsByStatus, sc)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows2, err := s.Pool.Query(ctx, `
		SELECT status, COUNT(*)::int FROM hardware_stock_sims
		WHERE tenant_id=$1 GROUP BY status ORDER BY status`, tenantID)
	if err != nil {
		return err
	}
	defer rows2.Close()
	out.SimsByStatus = make([]hardwarelifecycle.StatusCount, 0)
	for rows2.Next() {
		var sc hardwarelifecycle.StatusCount
		if err := rows2.Scan(&sc.Status, &sc.Count); err != nil {
			return err
		}
		out.SimsByStatus = append(out.SimsByStatus, sc)
	}
	return rows2.Err()
}

func (s *Service) fillFleetRollup(ctx context.Context, tenantID string, out *hardwarelifecycle.FleetRollup) error {
	if err := s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE COALESCE(vehicle_id,'') <> '')::int,
			COUNT(*) FILTER (WHERE COALESCE(vehicle_id,'') = '')::int
		FROM devices WHERE tenant_id=$1`, tenantID).Scan(&out.AssignedDevices, &out.UnassignedDevices); err != nil {
		return err
	}
	return s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE vcs.presence = 'online')::int,
			COUNT(*) FILTER (WHERE vcs.presence = 'stale')::int,
			COUNT(*) FILTER (WHERE vcs.presence = 'offline' OR vcs.presence IS NULL OR vcs.presence = '')::int
		FROM devices d
		JOIN vehicles v ON v.id = d.vehicle_id AND v.tenant_id = d.tenant_id
		LEFT JOIN vehicle_current_state vcs ON vcs.vehicle_id = v.id AND vcs.tenant_id = v.tenant_id
		WHERE d.tenant_id=$1 AND COALESCE(d.vehicle_id,'') <> ''`, tenantID).Scan(&out.Online, &out.Stale, &out.Offline)
}

func (s *Service) installRollup(ctx context.Context, tenantID string, since time.Time) (hardwarelifecycle.InstallRollup, error) {
	var out hardwarelifecycle.InstallRollup
	err := s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE started_at IS NOT NULL AND started_at >= $2)::int,
			COUNT(*) FILTER (WHERE finished_at IS NOT NULL AND finished_at >= $2 AND status IN ('passed','failed'))::int,
			COUNT(*) FILTER (WHERE finished_at IS NOT NULL AND finished_at >= $2 AND status = 'passed')::int,
			COUNT(*) FILTER (WHERE finished_at IS NOT NULL AND finished_at >= $2 AND status = 'failed')::int
		FROM installation_sessions WHERE tenant_id=$1`, tenantID, since).Scan(
		&out.Started, &out.Completed, &out.Passed, &out.Failed,
	)
	return out, err
}

func (s *Service) rmaRollup(ctx context.Context, tenantID string, since time.Time) (hardwarelifecycle.RMARollup, error) {
	var out hardwarelifecycle.RMARollup
	err := s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status NOT IN ('closed','rejected'))::int,
			COUNT(*) FILTER (WHERE created_at >= $2)::int,
			COUNT(*) FILTER (WHERE updated_at >= $2 AND status IN ('closed','rejected'))::int
		FROM rma_cases WHERE tenant_id=$1`, tenantID, since).Scan(
		&out.Open, &out.OpenedInWindow, &out.ClosedInWindow,
	)
	return out, err
}

func (s *Service) warrantyRollup(ctx context.Context, tenantID string) (hardwarelifecycle.WarrantyRollup, error) {
	var out hardwarelifecycle.WarrantyRollup
	err := s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status='active' AND ends_at > now())::int,
			COUNT(*) FILTER (WHERE status='active' AND ends_at > now() AND ends_at <= now() + interval '30 days')::int
		FROM device_warranties WHERE tenant_id=$1`, tenantID).Scan(&out.Active, &out.ExpiringSoon)
	return out, err
}

func (s *Service) topFailedInstalls(ctx context.Context, tenantID string, since time.Time) ([]hardwarelifecycle.FailedInstallRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, device_id, COALESCE(vehicle_id,''), finished_at
		FROM installation_sessions
		WHERE tenant_id=$1 AND status=$2 AND finished_at IS NOT NULL AND finished_at >= $3
		ORDER BY finished_at DESC
		LIMIT 10`, tenantID, installations.StatusFailed, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]hardwarelifecycle.FailedInstallRow, 0)
	for rows.Next() {
		var row hardwarelifecycle.FailedInstallRow
		var finished sql.NullTime
		if err := rows.Scan(&row.SessionID, &row.DeviceID, &row.VehicleID, &finished); err != nil {
			return nil, err
		}
		if finished.Valid {
			t := finished.Time.UTC()
			row.FinishedAt = &t
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) DeviceLifecycle(ctx context.Context, tenantID, deviceID string, includeOTA bool) (hardwarelifecycle.DeviceLifecycle, error) {
	var vehicleID string
	if err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(vehicle_id,'') FROM devices WHERE id=$1 AND tenant_id=$2`, deviceID, tenantID).Scan(&vehicleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return hardwarelifecycle.DeviceLifecycle{}, apperr.NotFound("device")
		}
		return hardwarelifecycle.DeviceLifecycle{}, err
	}
	out := hardwarelifecycle.DeviceLifecycle{
		DeviceID:    deviceID,
		VehicleID:   vehicleID,
		Assignments: make([]hardwarelifecycle.AssignmentRow, 0),
		Accessories: make([]hardwarelifecycle.Accessory, 0),
	}
	if item, ok, err := s.loadStockItemByDevice(ctx, tenantID, deviceID); err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	} else if ok {
		out.StockItem = &item
	}
	if sim, ok, err := s.loadSIMByDevice(ctx, tenantID, deviceID); err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	} else if ok {
		out.SIM = &sim
	}
	if inst, ok, err := s.loadLastInstall(ctx, tenantID, deviceID); err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	} else if ok {
		out.LastInstall = &inst
	}
	assigns, err := s.loadAssignments(ctx, tenantID, deviceID)
	if err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	}
	out.Assignments = assigns
	if war, ok, err := s.loadActiveWarranty(ctx, tenantID, deviceID); err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	} else if ok {
		out.Warranty = &war
	}
	if rma, ok, err := s.loadOpenRMA(ctx, tenantID, deviceID); err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	} else if ok {
		out.OpenRMA = &rma
	}
	if includeOTA {
		if ota, ok, err := s.loadLastOTA(ctx, tenantID, deviceID); err != nil {
			return hardwarelifecycle.DeviceLifecycle{}, err
		} else if ok {
			out.LastOTA = &ota
		}
	}
	accs, err := s.listAccessoriesForDevice(ctx, tenantID, deviceID, vehicleID)
	if err != nil {
		return hardwarelifecycle.DeviceLifecycle{}, err
	}
	out.Accessories = accs
	if vehicleID != "" {
		_ = s.Pool.QueryRow(ctx, `
			SELECT COALESCE(presence,'') FROM vehicle_current_state
			WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&out.Presence)
	}
	stockStatus := ""
	if out.StockItem != nil {
		stockStatus = out.StockItem.Status
	}
	hasInstall := out.LastInstall != nil &&
		(out.LastInstall.Status == installations.StatusDraft || out.LastInstall.Status == installations.StatusInProgress)
	out.Stage = hardwarelifecycle.ComputeStage(hardwarelifecycle.StageInput{
		HasOpenRMA:       out.OpenRMA != nil,
		HasActiveInstall: hasInstall,
		StockStatus:      stockStatus,
		DeviceVehicleID:  vehicleID,
	})
	return out, nil
}

func (s *Service) SIMAlerts(ctx context.Context, tenantID, kind string, agingDays int) ([]hardwarelifecycle.SIMAlert, error) {
	if agingDays <= 0 {
		agingDays = hardwarelifecycle.DefaultSIMAgingDays
	}
	agingCutoff := time.Now().UTC().AddDate(0, 0, -agingDays)
	out := make([]hardwarelifecycle.SIMAlert, 0)
	kind = strings.TrimSpace(kind)

	addKind := func(k string) bool {
		return kind == "" || kind == k
	}

	if addKind(hardwarelifecycle.SIMAlertOrphanAssigned) {
		rows, err := s.Pool.Query(ctx, `
			SELECT s.id, s.iccid, COALESCE(s.device_id,''), COALESCE(s.carrier,'')
			FROM hardware_stock_sims s
			WHERE s.tenant_id=$1 AND s.status=$2
			  AND (
			    COALESCE(s.device_id,'') = ''
			    OR NOT EXISTS (
			      SELECT 1 FROM devices d
			      WHERE d.id = s.device_id AND d.tenant_id = s.tenant_id AND COALESCE(d.vehicle_id,'') <> ''
			    )
			  )`, tenantID, inventory.StatusAssigned)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a hardwarelifecycle.SIMAlert
			a.Kind = hardwarelifecycle.SIMAlertOrphanAssigned
			if err := rows.Scan(&a.SimID, &a.ICCID, &a.DeviceID, &a.Carrier); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, a)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	for _, pair := range []struct {
		kind     string
		presence string
	}{
		{hardwarelifecycle.SIMAlertDeviceStale, "stale"},
		{hardwarelifecycle.SIMAlertDeviceOffline, "offline"},
	} {
		if !addKind(pair.kind) {
			continue
		}
		rows, err := s.Pool.Query(ctx, `
			SELECT s.id, s.iccid, s.device_id, COALESCE(s.carrier,'')
			FROM hardware_stock_sims s
			JOIN devices d ON d.id = s.device_id AND d.tenant_id = s.tenant_id
			JOIN vehicles v ON v.id = d.vehicle_id AND v.tenant_id = d.tenant_id
			LEFT JOIN vehicle_current_state vcs ON vcs.vehicle_id = v.id AND vcs.tenant_id = v.tenant_id
			WHERE s.tenant_id=$1 AND s.status=$2 AND COALESCE(s.device_id,'') <> ''
			  AND (
			    ($3 = 'stale' AND vcs.presence = 'stale')
			    OR ($3 = 'offline' AND (vcs.presence = 'offline' OR vcs.presence IS NULL OR vcs.presence = ''))
			  )`, tenantID, inventory.StatusAssigned, pair.presence)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a hardwarelifecycle.SIMAlert
			a.Kind = pair.kind
			if err := rows.Scan(&a.SimID, &a.ICCID, &a.DeviceID, &a.Carrier); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, a)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	if addKind(hardwarelifecycle.SIMAlertInStockAging) {
		rows, err := s.Pool.Query(ctx, `
			SELECT id, iccid, COALESCE(carrier,'')
			FROM hardware_stock_sims
			WHERE tenant_id=$1 AND status=$2 AND created_at < $3
			ORDER BY created_at ASC`, tenantID, inventory.StatusInStock, agingCutoff)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a hardwarelifecycle.SIMAlert
			a.Kind = hardwarelifecycle.SIMAlertInStockAging
			if err := rows.Scan(&a.SimID, &a.ICCID, &a.Carrier); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, a)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) listAccessoriesForDevice(ctx context.Context, tenantID, deviceID, vehicleID string) ([]hardwarelifecycle.Accessory, error) {
	q := `
		SELECT id, tenant_id, COALESCE(device_id,''), COALESCE(vehicle_id,''), accessory_type,
		       label, serial, COALESCE(device_model_id,''), installed_at, removed_at, notes, created_at, updated_at
		FROM device_accessories
		WHERE tenant_id=$1 AND removed_at IS NULL AND (device_id=$2`
	args := []any{tenantID, deviceID}
	if vehicleID != "" {
		q += ` OR vehicle_id=$3)`
		args = append(args, vehicleID)
	} else {
		q += `)`
	}
	q += ` ORDER BY installed_at DESC, created_at DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAccessories(rows)
}

func (s *Service) ListAccessories(ctx context.Context, tenantID, deviceID, vehicleID string) ([]hardwarelifecycle.Accessory, error) {
	q := `
		SELECT id, tenant_id, COALESCE(device_id,''), COALESCE(vehicle_id,''), accessory_type,
		       label, serial, COALESCE(device_model_id,''), installed_at, removed_at, notes, created_at, updated_at
		FROM device_accessories
		WHERE tenant_id=$1 AND removed_at IS NULL`
	args := []any{tenantID}
	if deviceID != "" {
		args = append(args, deviceID)
		q += fmt.Sprintf(` AND device_id=$%d`, len(args))
	}
	if vehicleID != "" {
		args = append(args, vehicleID)
		q += fmt.Sprintf(` AND vehicle_id=$%d`, len(args))
	}
	q += ` ORDER BY installed_at DESC, created_at DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAccessories(rows)
}

func (s *Service) CreateAccessory(ctx context.Context, tenantID string, in hardwarelifecycle.CreateAccessoryInput) (hardwarelifecycle.Accessory, error) {
	deviceID := strings.TrimSpace(in.DeviceID)
	vehicleID := strings.TrimSpace(in.VehicleID)
	if deviceID == "" && vehicleID == "" {
		return hardwarelifecycle.Accessory{}, apperr.Validation("deviceId or vehicleId required")
	}
	accType, err := hardwarelifecycle.NormalizeAccessoryType(in.AccessoryType)
	if err != nil {
		return hardwarelifecycle.Accessory{}, err
	}
	var active int
	if err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM device_accessories
		WHERE tenant_id=$1 AND removed_at IS NULL`, tenantID).Scan(&active); err != nil {
		return hardwarelifecycle.Accessory{}, err
	}
	if active >= hardwarelifecycle.MaxAccessories {
		return hardwarelifecycle.Accessory{}, apperr.Validation("accessory limit reached")
	}
	if deviceID != "" {
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM devices WHERE id=$1 AND tenant_id=$2)`, deviceID, tenantID).Scan(&ok); err != nil {
			return hardwarelifecycle.Accessory{}, err
		}
		if !ok {
			return hardwarelifecycle.Accessory{}, apperr.NotFound("device")
		}
	}
	if vehicleID != "" {
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2)`, vehicleID, tenantID).Scan(&ok); err != nil {
			return hardwarelifecycle.Accessory{}, err
		}
		if !ok {
			return hardwarelifecycle.Accessory{}, apperr.NotFound("vehicle")
		}
	}
	now := time.Now().UTC()
	a := hardwarelifecycle.Accessory{
		ID:            ids.New("dac"),
		TenantID:      tenantID,
		DeviceID:      deviceID,
		VehicleID:     vehicleID,
		AccessoryType: accType,
		Label:         strings.TrimSpace(in.Label),
		Serial:        strings.TrimSpace(in.Serial),
		DeviceModelID: strings.TrimSpace(in.DeviceModelID),
		InstalledAt:   now,
		Notes:         strings.TrimSpace(in.Notes),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO device_accessories (
			id, tenant_id, device_id, vehicle_id, accessory_type, label, serial,
			device_model_id, installed_at, notes, created_at, updated_at
		) VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),$5,$6,$7,NULLIF($8,''),$9,$10,$11,$12)`,
		a.ID, tenantID, a.DeviceID, a.VehicleID, a.AccessoryType, a.Label, a.Serial,
		a.DeviceModelID, a.InstalledAt, a.Notes, a.CreatedAt, a.UpdatedAt,
	)
	if err != nil {
		return hardwarelifecycle.Accessory{}, err
	}
	return a, nil
}

func (s *Service) PatchAccessory(ctx context.Context, tenantID, id string, in hardwarelifecycle.PatchAccessoryInput) (hardwarelifecycle.Accessory, error) {
	cur, err := s.loadAccessory(ctx, tenantID, id)
	if err != nil {
		return hardwarelifecycle.Accessory{}, err
	}
	if in.Label != nil {
		cur.Label = strings.TrimSpace(*in.Label)
	}
	if in.Serial != nil {
		cur.Serial = strings.TrimSpace(*in.Serial)
	}
	if in.DeviceModelID != nil {
		cur.DeviceModelID = strings.TrimSpace(*in.DeviceModelID)
	}
	if in.Notes != nil {
		cur.Notes = strings.TrimSpace(*in.Notes)
	}
	if in.RemovedAt != nil {
		t := in.RemovedAt.UTC()
		cur.RemovedAt = &t
	}
	cur.UpdatedAt = time.Now().UTC()
	_, err = s.Pool.Exec(ctx, `
		UPDATE device_accessories SET label=$1, serial=$2, device_model_id=NULLIF($3,''),
			notes=$4, removed_at=$5, updated_at=$6
		WHERE id=$7 AND tenant_id=$8`,
		cur.Label, cur.Serial, cur.DeviceModelID, cur.Notes, cur.RemovedAt, cur.UpdatedAt, id, tenantID,
	)
	if err != nil {
		return hardwarelifecycle.Accessory{}, err
	}
	return cur, nil
}

func (s *Service) DeleteAccessory(ctx context.Context, tenantID, id string) error {
	now := time.Now().UTC()
	tag, err := s.Pool.Exec(ctx, `
		UPDATE device_accessories SET removed_at=$1, updated_at=$1
		WHERE id=$2 AND tenant_id=$3 AND removed_at IS NULL`, now, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("accessory")
	}
	return nil
}

func (s *Service) loadStockItemByDevice(ctx context.Context, tenantID, deviceID string) (inventory.Item, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, site_id, sku, model, serial, imei, status,
		       COALESCE(device_id,''), COALESCE(vehicle_id,''), COALESCE(sim_id,''),
		       reserved_for, notes, created_at, updated_at
		FROM hardware_stock_items
		WHERE tenant_id=$1 AND device_id=$2
		ORDER BY updated_at DESC LIMIT 1`, tenantID, deviceID)
	var it inventory.Item
	err := row.Scan(
		&it.ID, &it.TenantID, &it.SiteID, &it.SKU, &it.Model, &it.Serial, &it.IMEI, &it.Status,
		&it.DeviceID, &it.VehicleID, &it.SimID, &it.ReservedFor, &it.Notes, &it.CreatedAt, &it.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return inventory.Item{}, false, nil
	}
	if err != nil {
		return inventory.Item{}, false, err
	}
	return it, true, nil
}

func (s *Service) loadSIMByDevice(ctx context.Context, tenantID, deviceID string) (inventory.SIM, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, site_id, iccid, msisdn, carrier, status,
		       COALESCE(item_id,''), COALESCE(device_id,''), reserved_for, notes, created_at, updated_at
		FROM hardware_stock_sims
		WHERE tenant_id=$1 AND device_id=$2
		ORDER BY updated_at DESC LIMIT 1`, tenantID, deviceID)
	var sim inventory.SIM
	err := row.Scan(
		&sim.ID, &sim.TenantID, &sim.SiteID, &sim.ICCID, &sim.MSISDN, &sim.Carrier, &sim.Status,
		&sim.ItemID, &sim.DeviceID, &sim.ReservedFor, &sim.Notes, &sim.CreatedAt, &sim.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return inventory.SIM{}, false, nil
	}
	if err != nil {
		return inventory.SIM{}, false, err
	}
	return sim, true, nil
}

func (s *Service) loadLastInstall(ctx context.Context, tenantID, deviceID string) (hardwarelifecycle.InstallSummary, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, status, COALESCE(vehicle_id,''), started_at, finished_at
		FROM installation_sessions
		WHERE tenant_id=$1 AND device_id=$2
		ORDER BY created_at DESC LIMIT 1`, tenantID, deviceID)
	var inst hardwarelifecycle.InstallSummary
	var started, finished sql.NullTime
	err := row.Scan(&inst.ID, &inst.Status, &inst.VehicleID, &started, &finished)
	if errors.Is(err, pgx.ErrNoRows) {
		return hardwarelifecycle.InstallSummary{}, false, nil
	}
	if err != nil {
		return hardwarelifecycle.InstallSummary{}, false, err
	}
	if started.Valid {
		t := started.Time.UTC()
		inst.StartedAt = &t
	}
	if finished.Valid {
		t := finished.Time.UTC()
		inst.FinishedAt = &t
	}
	return inst, true, nil
}

func (s *Service) loadAssignments(ctx context.Context, tenantID, deviceID string) ([]hardwarelifecycle.AssignmentRow, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, vehicle_id, assigned_at, unassigned_at, reason
		FROM device_assignments
		WHERE tenant_id=$1 AND device_id=$2
		ORDER BY assigned_at DESC
		LIMIT 5`, tenantID, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]hardwarelifecycle.AssignmentRow, 0)
	for rows.Next() {
		var row hardwarelifecycle.AssignmentRow
		var unassigned sql.NullTime
		if err := rows.Scan(&row.ID, &row.VehicleID, &row.AssignedAt, &unassigned, &row.Reason); err != nil {
			return nil, err
		}
		if unassigned.Valid {
			t := unassigned.Time.UTC()
			row.UnassignedAt = &t
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) loadActiveWarranty(ctx context.Context, tenantID, deviceID string) (hardwarelifecycle.WarrantySummary, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, status, provider, ends_at
		FROM device_warranties
		WHERE tenant_id=$1 AND device_id=$2 AND status=$3 AND ends_at > now()
		ORDER BY ends_at DESC LIMIT 1`, tenantID, deviceID, warranty.StatusActive)
	var w hardwarelifecycle.WarrantySummary
	err := row.Scan(&w.ID, &w.Status, &w.Provider, &w.EndsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return hardwarelifecycle.WarrantySummary{}, false, nil
	}
	if err != nil {
		return hardwarelifecycle.WarrantySummary{}, false, err
	}
	return w, true, nil
}

func (s *Service) loadOpenRMA(ctx context.Context, tenantID, deviceID string) (hardwarelifecycle.RMASummary, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, status, reason, created_at
		FROM rma_cases
		WHERE tenant_id=$1 AND device_id=$2 AND status NOT IN ($3,$4)
		ORDER BY created_at DESC LIMIT 1`,
		tenantID, deviceID, warranty.RMAClosed, warranty.RMARejected)
	var r hardwarelifecycle.RMASummary
	err := row.Scan(&r.ID, &r.Status, &r.Reason, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return hardwarelifecycle.RMASummary{}, false, nil
	}
	if err != nil {
		return hardwarelifecycle.RMASummary{}, false, err
	}
	return r, true, nil
}

func (s *Service) loadLastOTA(ctx context.Context, tenantID, deviceID string) (hardwarelifecycle.OTASummary, bool, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT campaign_id, state, updated_at
		FROM ota_campaign_devices
		WHERE tenant_id=$1 AND device_id=$2
		ORDER BY updated_at DESC LIMIT 1`, tenantID, deviceID)
	var o hardwarelifecycle.OTASummary
	err := row.Scan(&o.CampaignID, &o.State, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return hardwarelifecycle.OTASummary{}, false, nil
	}
	if err != nil {
		return hardwarelifecycle.OTASummary{}, false, err
	}
	return o, true, nil
}

func (s *Service) loadAccessory(ctx context.Context, tenantID, id string) (hardwarelifecycle.Accessory, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, COALESCE(device_id,''), COALESCE(vehicle_id,''), accessory_type,
		       label, serial, COALESCE(device_model_id,''), installed_at, removed_at, notes, created_at, updated_at
		FROM device_accessories WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	rows, err := scanAccessoryRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return hardwarelifecycle.Accessory{}, apperr.NotFound("accessory")
	}
	return rows, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccessoryRow(row rowScanner) (hardwarelifecycle.Accessory, error) {
	var a hardwarelifecycle.Accessory
	var removed sql.NullTime
	err := row.Scan(
		&a.ID, &a.TenantID, &a.DeviceID, &a.VehicleID, &a.AccessoryType,
		&a.Label, &a.Serial, &a.DeviceModelID, &a.InstalledAt, &removed, &a.Notes, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return hardwarelifecycle.Accessory{}, err
	}
	if removed.Valid {
		t := removed.Time.UTC()
		a.RemovedAt = &t
	}
	return a, nil
}

func scanAccessories(rows pgx.Rows) ([]hardwarelifecycle.Accessory, error) {
	out := make([]hardwarelifecycle.Accessory, 0)
	for rows.Next() {
		var a hardwarelifecycle.Accessory
		var removed sql.NullTime
		if err := rows.Scan(
			&a.ID, &a.TenantID, &a.DeviceID, &a.VehicleID, &a.AccessoryType,
			&a.Label, &a.Serial, &a.DeviceModelID, &a.InstalledAt, &removed, &a.Notes, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if removed.Valid {
			t := removed.Time.UTC()
			a.RemovedAt = &t
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
