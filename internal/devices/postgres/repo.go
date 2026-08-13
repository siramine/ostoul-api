package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type DeviceRepo struct{ Pool *pgxpool.Pool }

const deviceColumns = `id, tenant_id, imei, serial, model, COALESCE(kind, 'hardware'), vehicle_id, state, firmware, last_message_at, deleted_at`

func scanDevice(scan func(dest ...any) error) (devices.Device, error) {
	var d devices.Device
	var kind string
	var last *time.Time
	err := scan(&d.ID, &d.TenantID, &d.IMEI, &d.Serial, &d.Model, &kind, &d.VehicleID, &d.State, &d.Firmware, &last, &d.DeletedAt)
	if err != nil {
		return devices.Device{}, err
	}
	d.Kind = devices.Kind(kind)
	if d.Kind == "" {
		d.Kind = devices.KindHardware
	}
	if last != nil {
		d.LastMessageAt = *last
	}
	return d, nil
}

func (r *DeviceRepo) Create(ctx context.Context, d devices.Device) (devices.Device, error) {
	if d.ID == "" {
		d.ID = ids.New("dev")
	}
	if d.State == "" {
		d.State = devices.StateUnassigned
	}
	if d.Kind == "" {
		d.Kind = devices.KindHardware
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO devices (id, tenant_id, imei, serial, model, kind, vehicle_id, state, firmware, last_message_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		d.ID, d.TenantID, d.IMEI, d.Serial, d.Model, d.Kind, d.VehicleID, d.State, d.Firmware, nullTime(d.LastMessageAt))
	return d, err
}

func (r *DeviceRepo) GetByIMEI(ctx context.Context, tenantID, imei string) (devices.Device, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+deviceColumns+`
		FROM devices WHERE tenant_id=$1 AND imei=$2 AND deleted_at IS NULL`, tenantID, imei)
	d, err := scanDevice(row.Scan)
	if err != nil {
		return devices.Device{}, apperr.NotFound("device")
	}
	return d, nil
}

func (r *DeviceRepo) Get(ctx context.Context, tenantID, id string) (devices.Device, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT `+deviceColumns+`
		FROM devices WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	d, err := scanDevice(row.Scan)
	if err != nil {
		return devices.Device{}, apperr.NotFound("device")
	}
	return d, nil
}

func (r *DeviceRepo) List(ctx context.Context, tenantID string) ([]devices.Device, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT `+deviceColumns+`
		FROM devices WHERE tenant_id=$1 AND deleted_at IS NULL ORDER BY serial`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []devices.Device
	for rows.Next() {
		d, err := scanDevice(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *DeviceRepo) Update(ctx context.Context, d devices.Device) (devices.Device, error) {
	if d.Kind == "" {
		d.Kind = devices.KindHardware
	}
	tag, err := r.Pool.Exec(ctx, `
		UPDATE devices SET imei=$3, serial=$4, model=$5, kind=$6, vehicle_id=$7, state=$8, firmware=$9, last_message_at=$10
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
		d.ID, d.TenantID, d.IMEI, d.Serial, d.Model, d.Kind, d.VehicleID, d.State, d.Firmware, nullTime(d.LastMessageAt))
	if err != nil {
		return devices.Device{}, err
	}
	if tag.RowsAffected() == 0 {
		return devices.Device{}, apperr.NotFound("device")
	}
	return d, nil
}

func (r *DeviceRepo) SoftDelete(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE devices SET deleted_at=now()
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("device")
	}
	return nil
}

func (r *DeviceRepo) Restore(ctx context.Context, tenantID, id string) error {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE devices SET deleted_at=NULL
		WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NOT NULL`, id, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("device")
	}
	return nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

type Mapper struct{ Pool *pgxpool.Pool }

func (m *Mapper) OstoulID(ctx context.Context, traccarDeviceID string) (devices.Mapping, error) {
	var mapping devices.Mapping
	err := m.Pool.QueryRow(ctx, `
		SELECT m.ostoul_device_id, m.traccar_device_id, m.tenant_id, COALESCE(d.vehicle_id, '')
		FROM device_mappings m
		LEFT JOIN devices d ON d.id = m.ostoul_device_id
		WHERE m.traccar_device_id=$1`, traccarDeviceID).
		Scan(&mapping.OstoulDeviceID, &mapping.TraccarDeviceID, &mapping.TenantID, &mapping.VehicleID)
	if err != nil {
		return devices.Mapping{}, apperr.NotFound("device mapping")
	}
	return mapping, nil
}

func (m *Mapper) TraccarID(ctx context.Context, ostoulDeviceID string) (devices.Mapping, error) {
	var mapping devices.Mapping
	err := m.Pool.QueryRow(ctx, `
		SELECT m.ostoul_device_id, m.traccar_device_id, m.tenant_id, COALESCE(d.vehicle_id, '')
		FROM device_mappings m
		LEFT JOIN devices d ON d.id = m.ostoul_device_id
		WHERE m.ostoul_device_id=$1`, ostoulDeviceID).
		Scan(&mapping.OstoulDeviceID, &mapping.TraccarDeviceID, &mapping.TenantID, &mapping.VehicleID)
	if err != nil {
		return devices.Mapping{}, apperr.NotFound("device mapping")
	}
	return mapping, nil
}

func (m *Mapper) Upsert(ctx context.Context, mapping devices.Mapping) error {
	_, err := m.Pool.Exec(ctx, `
		INSERT INTO device_mappings (ostoul_device_id, traccar_device_id, tenant_id)
		VALUES ($1,$2,$3)
		ON CONFLICT (ostoul_device_id) DO UPDATE
		SET traccar_device_id=EXCLUDED.traccar_device_id, tenant_id=EXCLUDED.tenant_id`,
		mapping.OstoulDeviceID, mapping.TraccarDeviceID, mapping.TenantID)
	return err
}

type DeviceService struct {
	Repo     *DeviceRepo
	Mapper   devices.Mapper
	Commands devices.CommandPort
}

func (s *DeviceService) Provision(ctx context.Context, tenantID, imei, serial, model string) (devices.Device, error) {
	d, err := s.Repo.Create(ctx, devices.Device{
		TenantID: tenantID,
		IMEI:     imei,
		Serial:   serial,
		Model:    model,
		Kind:     devices.KindHardware,
		State:    devices.StateUnassigned,
	})
	if err != nil {
		return devices.Device{}, err
	}
	if s.Commands == nil {
		return d, nil
	}
	if err := s.linkTraccar(ctx, &d); err != nil {
		d.State = devices.StateFailed
		_, _ = s.Repo.Update(ctx, d)
		return d, err
	}
	d.Mapped = true
	return d, nil
}

// EnsureMobileDriver returns the virtual phone-GPS device for a vehicle (no Traccar).
func (s *DeviceService) EnsureMobileDriver(ctx context.Context, tenantID, vehicleID string) (devices.Device, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return devices.Device{}, apperr.Validation("vehicleId required")
	}
	imei := "MOBILE-" + vehicleID
	existing, err := s.Repo.GetByIMEI(ctx, tenantID, imei)
	if err == nil {
		if existing.VehicleID != vehicleID || existing.Kind != devices.KindMobileDriver {
			existing.VehicleID = vehicleID
			existing.Kind = devices.KindMobileDriver
			if existing.State == devices.StateUnassigned {
				existing.State = devices.StateOffline
			}
			return s.Repo.Update(ctx, existing)
		}
		return existing, nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) && ae.Code != apperr.CodeNotFound {
		return devices.Device{}, err
	}
	if err != nil && ae == nil {
		return devices.Device{}, err
	}
	return s.Repo.Create(ctx, devices.Device{
		TenantID:  tenantID,
		IMEI:      imei,
		Serial:    imei,
		Model:     "mobile_driver",
		Kind:      devices.KindMobileDriver,
		VehicleID: vehicleID,
		State:     devices.StateOffline,
	})
}

// FreshestHardwareLastMessage returns the newest hardware last_message_at for a vehicle.
func (s *DeviceService) FreshestHardwareLastMessage(ctx context.Context, tenantID, vehicleID string) (time.Time, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return time.Time{}, nil
	}
	var last *time.Time
	err := s.Repo.Pool.QueryRow(ctx, `
		SELECT MAX(last_message_at)
		FROM devices
		WHERE tenant_id=$1 AND vehicle_id=$2 AND deleted_at IS NULL
		  AND COALESCE(kind, 'hardware') = 'hardware'
		  AND last_message_at IS NOT NULL`, tenantID, vehicleID).Scan(&last)
	if err != nil {
		return time.Time{}, err
	}
	if last == nil {
		return time.Time{}, nil
	}
	return last.UTC(), nil
}

func (s *DeviceService) EnsureMapping(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if s.Commands == nil {
		return s.withMapped(ctx, d), nil
	}
	if err := s.linkTraccar(ctx, &d); err != nil {
		d.State = devices.StateFailed
		_, _ = s.Repo.Update(ctx, d)
		return d, err
	}
	if d.State == devices.StateFailed {
		d.State = devices.StateUnassigned
		if d.VehicleID != "" {
			d.State = devices.StateOffline
		}
		d, err = s.Repo.Update(ctx, d)
		if err != nil {
			return devices.Device{}, err
		}
	}
	d.Mapped = true
	return d, nil
}

func (s *DeviceService) linkTraccar(ctx context.Context, d *devices.Device) error {
	uniqueID := d.IMEI
	if uniqueID == "" {
		uniqueID = d.Serial
	}
	if uniqueID == "" {
		return apperr.Validation("imei or serial required for Traccar mapping")
	}
	name := d.Serial
	if name == "" {
		name = uniqueID
	}
	traccarID, err := s.Commands.EnsureDevice(ctx, uniqueID, name)
	if err != nil {
		if ae, ok := err.(*apperr.Error); ok {
			return ae
		}
		return apperr.Unavailable(err.Error())
	}
	if s.Mapper == nil {
		return apperr.Unavailable("device mapper not configured")
	}
	return s.Mapper.Upsert(ctx, devices.Mapping{
		OstoulDeviceID:  d.ID,
		TraccarDeviceID: traccarID,
		TenantID:        d.TenantID,
		VehicleID:       d.VehicleID,
	})
}

func (s *DeviceService) withMapped(ctx context.Context, d devices.Device) devices.Device {
	if s.Mapper == nil {
		return d
	}
	if _, err := s.Mapper.TraccarID(ctx, d.ID); err == nil {
		d.Mapped = true
	}
	return d
}

func (s *DeviceService) Get(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	d = s.withMapped(ctx, d)
	items := []devices.Device{d}
	s.attachDiagnostics(ctx, tenantID, items)
	return items[0], nil
}

func (s *DeviceService) GetByIMEI(ctx context.Context, tenantID, imei string) (devices.Device, error) {
	imei = strings.TrimSpace(imei)
	if imei == "" {
		return devices.Device{}, apperr.Validation("imei required", apperr.FieldIssue{Field: "imei", Issue: "required"})
	}
	d, err := s.Repo.GetByIMEI(ctx, tenantID, imei)
	if err != nil {
		return devices.Device{}, err
	}
	d = s.withMapped(ctx, d)
	items := []devices.Device{d}
	s.attachDiagnostics(ctx, tenantID, items)
	return items[0], nil
}

func (s *DeviceService) List(ctx context.Context, tenantID string) ([]devices.Device, error) {
	items, err := s.Repo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i] = s.withMapped(ctx, items[i])
	}
	s.attachDiagnostics(ctx, tenantID, items)
	return items, nil
}

// attachDiagnostics copies gsm/battery/ext_power/diag_updated_at from vehicle_current_state
// (same columns Reliability reads). Never invents values — missing rows leave fields nil.
func (s *DeviceService) attachDiagnostics(ctx context.Context, tenantID string, items []devices.Device) {
	if s.Repo == nil || s.Repo.Pool == nil || len(items) == 0 {
		return
	}
	deviceIDs := make([]string, 0, len(items))
	vehicleIDs := make([]string, 0, len(items))
	byDevice := make(map[string]int, len(items))
	byVehicle := make(map[string]int, len(items))
	for i := range items {
		deviceIDs = append(deviceIDs, items[i].ID)
		byDevice[items[i].ID] = i
		if vid := strings.TrimSpace(items[i].VehicleID); vid != "" {
			vehicleIDs = append(vehicleIDs, vid)
			byVehicle[vid] = i
		}
	}
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT
			COALESCE(NULLIF(device_id, ''), ''),
			COALESCE(NULLIF(vehicle_id, ''), ''),
			ext_power,
			battery_pct,
			gsm_signal,
			diag_updated_at
		FROM vehicle_current_state
		WHERE tenant_id=$1
		  AND (
			device_id = ANY($2::text[])
			OR vehicle_id = ANY($3::text[])
		  )`, tenantID, deviceIDs, vehicleIDs)
	if err != nil {
		return
	}
	defer rows.Close()
	type diag struct {
		ext           *bool
		battery, gsm  *float64
		diagUpdatedAt *time.Time
	}
	matched := make(map[int]diag, len(items))
	for rows.Next() {
		var deviceID, vehicleID string
		var ext *bool
		var battery, gsm *float64
		var diagAt *time.Time
		if err := rows.Scan(&deviceID, &vehicleID, &ext, &battery, &gsm, &diagAt); err != nil {
			return
		}
		idx, ok := -1, false
		if deviceID != "" {
			idx, ok = byDevice[deviceID]
		}
		if !ok && vehicleID != "" {
			idx, ok = byVehicle[vehicleID]
		}
		if !ok {
			continue
		}
		// Prefer a row that matched by device_id over a later vehicle-only match.
		if prev, exists := matched[idx]; exists && prev.diagUpdatedAt != nil && deviceID == "" {
			continue
		}
		matched[idx] = diag{ext: ext, battery: battery, gsm: gsm, diagUpdatedAt: diagAt}
	}
	for i, d := range matched {
		items[i].ExtPower = d.ext
		items[i].Battery = d.battery
		items[i].Signal = d.gsm
		items[i].DiagUpdatedAt = d.diagUpdatedAt
	}
}

func (s *DeviceService) Configure(ctx context.Context, tenantID, id string, config map[string]any) (devices.Device, error) {
	d, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if err := s.sendCommand(ctx, id, "custom", config); err != nil {
		return devices.Device{}, err
	}
	return d, nil
}

func (s *DeviceService) Reboot(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if err := s.sendCommand(ctx, id, "deviceReboot", nil); err != nil {
		return devices.Device{}, err
	}
	return d, nil
}

func (s *DeviceService) sendCommand(ctx context.Context, ostoulDeviceID, commandType string, attrs map[string]any) error {
	if s.Commands == nil {
		return apperr.Unavailable("traccar api token not configured")
	}
	if _, err := s.Commands.Send(ctx, ostoulDeviceID, commandType, attrs); err != nil {
		if ae, ok := err.(*apperr.Error); ok {
			return ae
		}
		return apperr.Unavailable(err.Error())
	}
	return nil
}

func (s *DeviceService) Assign(ctx context.Context, tenantID, id, vehicleID, actorID, reason string) (devices.Device, error) {
	if vehicleID == "" {
		return devices.Device{}, apperr.Validation("vehicleId required")
	}
	d, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return devices.Device{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var vehExists string
	if err := tx.QueryRow(ctx, `SELECT id FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`, vehicleID, tenantID).Scan(&vehExists); err != nil {
		return devices.Device{}, apperr.NotFound("vehicle")
	}

	now := time.Now().UTC()
	if err := closeOpenAssignments(ctx, tx, tenantID, id, "", now, actorID, reason); err != nil {
		return devices.Device{}, err
	}
	// End any open assignment on this vehicle and clear the prior device link.
	var priorDevice string
	_ = tx.QueryRow(ctx, `SELECT device_id FROM vehicles WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&priorDevice)
	if priorDevice != "" && priorDevice != id {
		if err := closeOpenAssignments(ctx, tx, tenantID, priorDevice, vehicleID, now, actorID, reason); err != nil {
			return devices.Device{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE devices SET vehicle_id='', state=$3
			WHERE id=$1 AND tenant_id=$2`, priorDevice, tenantID, devices.StateUnassigned); err != nil {
			return devices.Device{}, err
		}
	}
	if d.VehicleID != "" && d.VehicleID != vehicleID {
		if _, err := tx.Exec(ctx, `
			UPDATE vehicles SET device_id='', updated_at=$3
			WHERE id=$1 AND tenant_id=$2 AND device_id=$4`, d.VehicleID, tenantID, now, id); err != nil {
			return devices.Device{}, err
		}
	}

	state := d.State
	if state == devices.StateUnassigned || state == devices.StateFailed {
		state = devices.StateOffline
	}
	if _, err := tx.Exec(ctx, `
		UPDATE devices SET vehicle_id=$3, state=$4
		WHERE id=$1 AND tenant_id=$2`, id, tenantID, vehicleID, state); err != nil {
		return devices.Device{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE vehicles SET device_id=$3, updated_at=$4
		WHERE id=$1 AND tenant_id=$2`, vehicleID, tenantID, id, now); err != nil {
		return devices.Device{}, err
	}
	asgID := ids.New("asg")
	if _, err := tx.Exec(ctx, `
		INSERT INTO device_assignments (id, tenant_id, device_id, vehicle_id, assigned_at, actor_id, reason)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		asgID, tenantID, id, vehicleID, now, actorID, reason); err != nil {
		return devices.Device{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return devices.Device{}, err
	}
	return s.Get(ctx, tenantID, id)
}

func (s *DeviceService) Unassign(ctx context.Context, tenantID, id, actorID, reason string) (devices.Device, error) {
	d, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	tx, err := s.Repo.Pool.Begin(ctx)
	if err != nil {
		return devices.Device{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	if err := closeOpenAssignments(ctx, tx, tenantID, id, "", now, actorID, reason); err != nil {
		return devices.Device{}, err
	}
	if d.VehicleID != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE vehicles SET device_id='', updated_at=$3
			WHERE id=$1 AND tenant_id=$2 AND device_id=$4`, d.VehicleID, tenantID, now, id); err != nil {
			return devices.Device{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE devices SET vehicle_id='', state=$3
		WHERE id=$1 AND tenant_id=$2`, id, tenantID, devices.StateUnassigned); err != nil {
		return devices.Device{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return devices.Device{}, err
	}
	return s.Get(ctx, tenantID, id)
}

func closeOpenAssignments(ctx context.Context, tx pgx.Tx, tenantID, deviceID, vehicleID string, at time.Time, actorID, reason string) error {
	if vehicleID != "" {
		_, err := tx.Exec(ctx, `
			UPDATE device_assignments
			SET unassigned_at=$4,
			    actor_id=CASE WHEN $5<>'' THEN $5 ELSE actor_id END,
			    reason=CASE WHEN $6<>'' THEN $6 ELSE reason END
			WHERE tenant_id=$1 AND device_id=$2 AND vehicle_id=$3 AND unassigned_at IS NULL`,
			tenantID, deviceID, vehicleID, at, actorID, reason)
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE device_assignments
		SET unassigned_at=$3,
		    actor_id=CASE WHEN $4<>'' THEN $4 ELSE actor_id END,
		    reason=CASE WHEN $5<>'' THEN $5 ELSE reason END
		WHERE tenant_id=$1 AND device_id=$2 AND unassigned_at IS NULL`,
		tenantID, deviceID, at, actorID, reason)
	return err
}

func (s *DeviceService) ListAssignments(ctx context.Context, tenantID, id string) ([]devices.Assignment, error) {
	if _, err := s.Repo.Get(ctx, tenantID, id); err != nil {
		return nil, err
	}
	rows, err := s.Repo.Pool.Query(ctx, `
		SELECT id, tenant_id, device_id, vehicle_id, assigned_at, unassigned_at, actor_id, reason
		FROM device_assignments
		WHERE tenant_id=$1 AND device_id=$2
		ORDER BY assigned_at DESC`, tenantID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []devices.Assignment
	for rows.Next() {
		var a devices.Assignment
		if err := rows.Scan(&a.ID, &a.TenantID, &a.DeviceID, &a.VehicleID, &a.AssignedAt, &a.UnassignedAt, &a.ActorID, &a.Reason); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *DeviceService) SoftDelete(ctx context.Context, tenantID, id string) error {
	return s.Repo.SoftDelete(ctx, tenantID, id)
}

func (s *DeviceService) Restore(ctx context.Context, tenantID, id string) error {
	return s.Repo.Restore(ctx, tenantID, id)
}
