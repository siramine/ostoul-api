package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/devices"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

type DeviceRepo struct{ Pool *pgxpool.Pool }

func (r *DeviceRepo) Create(ctx context.Context, d devices.Device) (devices.Device, error) {
	if d.ID == "" {
		d.ID = ids.New("dev")
	}
	if d.State == "" {
		d.State = devices.StateUnassigned
	}
	_, err := r.Pool.Exec(ctx, `
		INSERT INTO devices (id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		d.ID, d.TenantID, d.IMEI, d.Serial, d.Model, d.VehicleID, d.State, d.Firmware, nullTime(d.LastMessageAt))
	return d, err
}

func (r *DeviceRepo) Get(ctx context.Context, tenantID, id string) (devices.Device, error) {
	var d devices.Device
	var last *time.Time
	err := r.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at
		FROM devices WHERE id=$1 AND tenant_id=$2`, id, tenantID).
		Scan(&d.ID, &d.TenantID, &d.IMEI, &d.Serial, &d.Model, &d.VehicleID, &d.State, &d.Firmware, &last)
	if err != nil {
		return devices.Device{}, apperr.NotFound("device")
	}
	if last != nil {
		d.LastMessageAt = *last
	}
	return d, nil
}

func (r *DeviceRepo) List(ctx context.Context, tenantID string) ([]devices.Device, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, tenant_id, imei, serial, model, vehicle_id, state, firmware, last_message_at
		FROM devices WHERE tenant_id=$1 ORDER BY serial`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []devices.Device
	for rows.Next() {
		var d devices.Device
		var last *time.Time
		if err := rows.Scan(&d.ID, &d.TenantID, &d.IMEI, &d.Serial, &d.Model, &d.VehicleID, &d.State, &d.Firmware, &last); err != nil {
			return nil, err
		}
		if last != nil {
			d.LastMessageAt = *last
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *DeviceRepo) Update(ctx context.Context, d devices.Device) (devices.Device, error) {
	tag, err := r.Pool.Exec(ctx, `
		UPDATE devices SET imei=$3, serial=$4, model=$5, vehicle_id=$6, state=$7, firmware=$8, last_message_at=$9
		WHERE id=$1 AND tenant_id=$2`,
		d.ID, d.TenantID, d.IMEI, d.Serial, d.Model, d.VehicleID, d.State, d.Firmware, nullTime(d.LastMessageAt))
	if err != nil {
		return devices.Device{}, err
	}
	if tag.RowsAffected() == 0 {
		return devices.Device{}, apperr.NotFound("device")
	}
	return d, nil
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
	Commands devices.CommandPort
}

func (s *DeviceService) Provision(ctx context.Context, tenantID, imei, serial, model string) (devices.Device, error) {
	return s.Repo.Create(ctx, devices.Device{
		TenantID: tenantID,
		IMEI:     imei,
		Serial:   serial,
		Model:    model,
		State:    devices.StateUnassigned,
	})
}
func (s *DeviceService) Get(ctx context.Context, tenantID, id string) (devices.Device, error) {
	return s.Repo.Get(ctx, tenantID, id)
}
func (s *DeviceService) List(ctx context.Context, tenantID string) ([]devices.Device, error) {
	return s.Repo.List(ctx, tenantID)
}

func (s *DeviceService) Configure(ctx context.Context, tenantID, id string, config map[string]any) (devices.Device, error) {
	d, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	if err := s.sendCommand(ctx, id, "custom", config); err != nil {
		return devices.Device{}, err
	}
	return d, nil
}

func (s *DeviceService) Reboot(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Repo.Get(ctx, tenantID, id)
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
	if err := s.Commands.Send(ctx, ostoulDeviceID, commandType, attrs); err != nil {
		if ae, ok := err.(*apperr.Error); ok {
			return ae
		}
		return apperr.Unavailable(err.Error())
	}
	return nil
}

func (s *DeviceService) Unassign(ctx context.Context, tenantID, id string) (devices.Device, error) {
	d, err := s.Repo.Get(ctx, tenantID, id)
	if err != nil {
		return devices.Device{}, err
	}
	d.VehicleID = ""
	d.State = devices.StateUnassigned
	return s.Repo.Update(ctx, d)
}
