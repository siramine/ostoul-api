package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// StateStore persists vehicle_current_state and mirrors EffectiveStatus onto vehicles.status.
type StateStore struct{ Pool *pgxpool.Pool }

// PositionUpdate is a telemetry fix applied to current-state.
type PositionUpdate struct {
	VehicleID  string
	TenantID   string
	DeviceID   string
	Lat        float64
	Lng        float64
	SpeedKmh   float64
	Heading    float64
	Ignition   *bool
	Attributes map[string]any
	OccurredAt time.Time
}

// sensorChannelValues maps O13 CC0 / W7 probe aliases onto VCS typed columns (nil = leave previous).
type sensorChannels struct {
	fuelPct     *float64
	fuelAt      *time.Time
	tempC       *float64
	tempAt      *time.Time
	humidityPct *float64
	humidityAt  *time.Time
	doorOpen    *bool
	doorAt      *time.Time
	engineHours *float64
	hoursAt     *time.Time
}

func sensorChannelValues(attrs map[string]any, at time.Time) sensorChannels {
	var s sensorChannels
	if s.fuelPct = telemetry.FuelLevelPct(attrs); s.fuelPct != nil {
		s.fuelAt = &at
	}
	if s.tempC = telemetry.TempC(attrs); s.tempC != nil {
		s.tempAt = &at
	}
	if s.humidityPct = telemetry.HumidityPct(attrs); s.humidityPct != nil {
		s.humidityAt = &at
	}
	if s.doorOpen = telemetry.DoorOpen(attrs); s.doorOpen != nil {
		s.doorAt = &at
	}
	if s.engineHours = telemetry.EngineHours(attrs); s.engineHours != nil {
		s.hoursAt = &at
	}
	return s
}

// diagnosticValues maps known Traccar (and vendor IO) attribute aliases into VCS columns.
// Prefer Traccar canonical keys (batteryLevel, rssi, sat, charge, power) over raw ioN.
// Traccar "battery" is volts — never treated as battery_pct.
func diagnosticValues(attrs map[string]any, at time.Time) (*bool, *float64, *float64, *int, *float64, *time.Time) {
	if len(attrs) == 0 {
		return nil, nil, nil, nil, nil, nil
	}
	extPower := attributeBool(attrs, "ext_power", "external_power", "extPower", "charge")
	if extPower == nil {
		// External supply voltage (Traccar KEY_POWER / Teltonika io66). Near-zero ⇒ disconnected.
		if powerV := attributeFloat(attrs, "power", "ext_voltage", "externalVoltage", "external_voltage", "io66"); powerV != nil {
			on := *powerV >= 6
			extPower = &on
		}
	}
	// Percent only — batteryLevel / Teltonika io113. Do not use Traccar "battery" (volts).
	batteryPct := attributeFloat(attrs, "batteryLevel", "battery_pct", "batteryPercent", "battery_level", "io113")
	gsmSignal := attributeFloat(attrs, "gsm_signal", "gsmSignal", "gsm", "signal", "rssi", "io21")
	satellites := attributeInt(attrs, "satellites", "satellite_count", "sat", "satVisible")
	gpsAccuracy := attributeFloat(attrs, "gps_accuracy_m", "gps_accuracy", "accuracy")
	if extPower == nil && batteryPct == nil && gsmSignal == nil && satellites == nil && gpsAccuracy == nil {
		return nil, nil, nil, nil, nil, nil
	}
	return extPower, batteryPct, gsmSignal, satellites, gpsAccuracy, &at
}

// syncFaultCodesTx updates VCS fault_codes when OBD/DTC attrs are present and appends timeline events on change.
func syncFaultCodesTx(
	ctx context.Context,
	tx pgx.Tx,
	tenantID, deviceID, vehicleID string,
	attrs map[string]any,
	at time.Time,
) error {
	codes, present := telemetry.FaultCodes(attrs)
	if !present || tenantID == "" || vehicleID == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var prevRaw []byte
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(fault_codes, '[]'::jsonb)
		FROM vehicle_current_state
		WHERE vehicle_id=$1 AND tenant_id=$2`, vehicleID, tenantID).Scan(&prevRaw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var prev []string
	if len(prevRaw) > 0 {
		_ = json.Unmarshal(prevRaw, &prev)
	}
	if telemetry.FaultCodesEqual(prev, codes) {
		return nil
	}
	raw, err := json.Marshal(codes)
	if err != nil {
		raw = []byte("[]")
	}
	tag, err := tx.Exec(ctx, `
		UPDATE vehicle_current_state
		SET fault_codes = $3::jsonb, fault_updated_at = $4
		WHERE vehicle_id=$1 AND tenant_id=$2`, vehicleID, tenantID, string(raw), at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	added, removed := telemetry.FaultCodesDiff(prev, codes)
	for _, code := range added {
		risk, category, summary := faultEventMeta(code)
		if err := insertDiagnosticEventTx(ctx, tx, tenantID, deviceID, vehicleID, "fault_code",
			summary, at, map[string]any{"code": code, "risk": risk, "category": category}); err != nil {
			return err
		}
	}
	for _, code := range removed {
		if err := insertDiagnosticEventTx(ctx, tx, tenantID, deviceID, vehicleID, "fault_cleared",
			"Fault code cleared: "+code, at, map[string]any{"code": code}); err != nil {
			return err
		}
	}
	return nil
}

func faultEventMeta(code string) (risk, category, summary string) {
	// Keep ingest free of maintenance import cycle — mirror RecommendFault summaries lightly.
	switch {
	case strings.HasPrefix(code, "P03"):
		return "high", "engine", "Fault code active: " + code + " (misfire family)"
	case strings.HasPrefix(code, "C"):
		return "high", "brakes", "Fault code active: " + code
	case strings.HasPrefix(code, "U"):
		return "high", "network", "Fault code active: " + code
	case strings.Contains(code, "OVERHEAT") || strings.Contains(code, "OIL"):
		return "critical", "engine", "Fault code active: " + code
	default:
		return "medium", "other", "Fault code active: " + code
	}
}

// insertDiagnosticEventTx appends one customer-safe diagnostic timeline row.
func insertDiagnosticEventTx(
	ctx context.Context,
	tx pgx.Tx,
	tenantID, deviceID, vehicleID, kind, summary string,
	at time.Time,
	attrs map[string]any,
) error {
	if tenantID == "" || vehicleID == "" || kind == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	raw := []byte("{}")
	if attrs != nil {
		if b, err := json.Marshal(attrs); err == nil && len(b) > 0 && string(b) != "null" {
			raw = b
		}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO device_diagnostic_events (id, tenant_id, device_id, vehicle_id, at, kind, summary, attrs)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		ids.New("dde"), tenantID, deviceID, vehicleID, at, kind, summary, raw)
	return err
}

func presenceDiagnosticKind(presence vehicles.Presence) (kind, summary string) {
	switch presence {
	case vehicles.PresenceOnline:
		return "presence_online", "Device reported online"
	case vehicles.PresenceOffline:
		return "presence_offline", "Device reported offline"
	case vehicles.PresenceStale:
		return "presence_stale", "Vehicle became stale (no recent telemetry)"
	default:
		return "", ""
	}
}

func attributeBool(attrs map[string]any, keys ...string) *bool {
	for _, key := range keys {
		v, ok := attrs[key]
		if !ok || v == nil {
			continue
		}
		switch value := v.(type) {
		case bool:
			return &value
		case float64:
			if value == 0 || value == 1 {
				b := value == 1
				return &b
			}
		case float32:
			if value == 0 || value == 1 {
				b := value == 1
				return &b
			}
		case int:
			if value == 0 || value == 1 {
				b := value == 1
				return &b
			}
		case int64:
			if value == 0 || value == 1 {
				b := value == 1
				return &b
			}
		case json.Number:
			f, err := value.Float64()
			if err == nil && (f == 0 || f == 1) {
				b := f == 1
				return &b
			}
		case string:
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "true", "1", "yes", "on":
				b := true
				return &b
			case "false", "0", "no", "off":
				b := false
				return &b
			}
		}
	}
	return nil
}

func attributeFloat(attrs map[string]any, keys ...string) *float64 {
	for _, key := range keys {
		v, ok := attrs[key]
		if !ok || v == nil {
			continue
		}
		switch value := v.(type) {
		case float64:
			return &value
		case float32:
			f := float64(value)
			return &f
		case int:
			f := float64(value)
			return &f
		case int64:
			f := float64(value)
			return &f
		case json.Number:
			f, err := value.Float64()
			if err == nil {
				return &f
			}
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err == nil {
				return &f
			}
		}
	}
	return nil
}

func attributeInt(attrs map[string]any, keys ...string) *int {
	for _, key := range keys {
		v, ok := attrs[key]
		if !ok || v == nil {
			continue
		}
		switch value := v.(type) {
		case int:
			return &value
		case int64:
			i := int(value)
			return &i
		case float64:
			i := int(value)
			return &i
		case float32:
			i := int(value)
			return &i
		case json.Number:
			i64, err := value.Int64()
			if err == nil {
				i := int(i64)
				return &i
			}
			f, err := value.Float64()
			if err == nil {
				i := int(f)
				return &i
			}
		case string:
			i64, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err == nil {
				i := int(i64)
				return &i
			}
		}
	}
	return nil
}

// UpsertFromPosition updates position/motion/presence when the fix is not stale.
// Returns the previous and new effective status (for optional change events).
func (s *StateStore) UpsertFromPosition(ctx context.Context, in PositionUpdate) (prev, next vehicles.Status, err error) {
	if in.VehicleID == "" || in.TenantID == "" {
		return "", "", nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	prev, next, err = s.ApplyPositionInTx(ctx, tx, in)
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return prev, next, nil
}

// ApplyPositionInTx applies a fix inside an open transaction (worker / status-aware path).
// Prefetches current state and mirrors EffectiveStatus onto vehicles.status when it changes.
func (s *StateStore) ApplyPositionInTx(ctx context.Context, tx pgx.Tx, in PositionUpdate) (prev, next vehicles.Status, err error) {
	return s.applyPositionInTx(ctx, tx, in, true)
}

// ApplyPositionInTxIngest dual-writes live state for the hot ingest path.
// Skips the pre-SELECT and vehicles.status motion sync; stale guards stay on the UPSERT WHERE.
// Presence recovery (stale/offline → online) appends a diagnostic timeline event.
// MarkStale (and SyncVehicleStatus) keep vehicles.status coherent.
func (s *StateStore) ApplyPositionInTxIngest(ctx context.Context, tx pgx.Tx, in PositionUpdate) error {
	return s.ApplyPositionsInTxIngest(ctx, tx, []PositionUpdate{in})
}

// ApplyPositionsInTxIngest pipelines many ingest VCS upserts in one pgx.Batch round-trip.
// When a fix recovers presence from stale/offline (or first insert), appends presence_online
// to device_diagnostic_events in the same statement.
func (s *StateStore) ApplyPositionsInTxIngest(ctx context.Context, tx pgx.Tx, ins []PositionUpdate) error {
	if len(ins) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	queued := 0
	for i := range ins {
		in := ins[i]
		if in.VehicleID == "" || in.TenantID == "" {
			continue
		}
		at := in.OccurredAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		motion := vehicles.DeriveMotion(in.SpeedKmh, in.Ignition)
		attrs := []byte("{}")
		if in.Attributes != nil {
			if raw, err := json.Marshal(in.Attributes); err == nil && len(raw) > 0 && string(raw) != "null" {
				attrs = raw
			}
		}
		extPower, batteryPct, gsmSignal, satellites, gpsAccuracy, diagAt := diagnosticValues(in.Attributes, at)
		sens := sensorChannelValues(in.Attributes, at)
		kind, summary := presenceDiagnosticKind(vehicles.PresenceOnline)
		b.Queue(`
			WITH prev AS (
				SELECT presence, COALESCE(device_id, '') AS device_id
				FROM vehicle_current_state
				WHERE vehicle_id = $1
			),
			upd AS (
				INSERT INTO vehicle_current_state (
					vehicle_id, tenant_id, presence, motion, device_id, lat, lng, speed_kmh, ignition, heading,
					attributes, last_event_at, last_position_at, last_online_at, ext_power, battery_pct, gsm_signal,
					satellites, gps_accuracy_m, diag_updated_at, fuel_level_pct, fuel_level_updated_at,
					temp_c, temp_updated_at, humidity_pct, humidity_updated_at, door_open, door_open_updated_at,
					engine_hours, engine_hours_updated_at, updated_at
				) VALUES ($1,$2,'online',$3,$4,$5,$6,$7,$8,$9,$10,$11,$11,$11,$12,$13,$14,$15,$16,$17,$18,$19,
					$20,$21,$22,$23,$24,$25,$26,$27,now())
				ON CONFLICT (vehicle_id) DO UPDATE SET
					presence = 'online',
					motion = EXCLUDED.motion,
					device_id = EXCLUDED.device_id,
					lat = EXCLUDED.lat,
					lng = EXCLUDED.lng,
					speed_kmh = EXCLUDED.speed_kmh,
					ignition = EXCLUDED.ignition,
					heading = EXCLUDED.heading,
					attributes = EXCLUDED.attributes,
					last_event_at = EXCLUDED.last_event_at,
					last_position_at = EXCLUDED.last_position_at,
					last_online_at = EXCLUDED.last_online_at,
					ext_power = COALESCE(EXCLUDED.ext_power, vehicle_current_state.ext_power),
					battery_pct = COALESCE(EXCLUDED.battery_pct, vehicle_current_state.battery_pct),
					gsm_signal = COALESCE(EXCLUDED.gsm_signal, vehicle_current_state.gsm_signal),
					satellites = COALESCE(EXCLUDED.satellites, vehicle_current_state.satellites),
					gps_accuracy_m = COALESCE(EXCLUDED.gps_accuracy_m, vehicle_current_state.gps_accuracy_m),
					diag_updated_at = COALESCE(EXCLUDED.diag_updated_at, vehicle_current_state.diag_updated_at),
					fuel_level_pct = COALESCE(EXCLUDED.fuel_level_pct, vehicle_current_state.fuel_level_pct),
					fuel_level_updated_at = COALESCE(EXCLUDED.fuel_level_updated_at, vehicle_current_state.fuel_level_updated_at),
					temp_c = COALESCE(EXCLUDED.temp_c, vehicle_current_state.temp_c),
					temp_updated_at = COALESCE(EXCLUDED.temp_updated_at, vehicle_current_state.temp_updated_at),
					humidity_pct = COALESCE(EXCLUDED.humidity_pct, vehicle_current_state.humidity_pct),
					humidity_updated_at = COALESCE(EXCLUDED.humidity_updated_at, vehicle_current_state.humidity_updated_at),
					door_open = COALESCE(EXCLUDED.door_open, vehicle_current_state.door_open),
					door_open_updated_at = COALESCE(EXCLUDED.door_open_updated_at, vehicle_current_state.door_open_updated_at),
					engine_hours = COALESCE(EXCLUDED.engine_hours, vehicle_current_state.engine_hours),
					engine_hours_updated_at = COALESCE(EXCLUDED.engine_hours_updated_at, vehicle_current_state.engine_hours_updated_at),
					updated_at = now()
				WHERE vehicle_current_state.last_position_at IS NULL
				   OR EXCLUDED.last_position_at > vehicle_current_state.last_position_at
				RETURNING vehicle_id, tenant_id, COALESCE(device_id, '') AS device_id
			)
			INSERT INTO device_diagnostic_events (id, tenant_id, device_id, vehicle_id, at, kind, summary, attrs)
			SELECT $28, upd.tenant_id, upd.device_id, upd.vehicle_id, $11, $29, $30,
				jsonb_build_object('from', COALESCE(prev.presence, ''), 'to', 'online')
			FROM upd
			LEFT JOIN prev ON true
			WHERE COALESCE(prev.presence, '') IS DISTINCT FROM 'online'`,
			in.VehicleID, in.TenantID, motion, in.DeviceID, in.Lat, in.Lng, in.SpeedKmh, in.Ignition, in.Heading, attrs, at,
			extPower, batteryPct, gsmSignal, satellites, gpsAccuracy, diagAt,
			sens.fuelPct, sens.fuelAt, sens.tempC, sens.tempAt, sens.humidityPct, sens.humidityAt,
			sens.doorOpen, sens.doorAt, sens.engineHours, sens.hoursAt,
			ids.New("dde"), kind, summary,
		)
		queued++
	}
	if queued == 0 {
		return nil
	}
	br := tx.SendBatch(ctx, b)
	for i := 0; i < queued; i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	// Fault codes: update after batch is closed (pgx rejects queries on a busy conn).
	for i := range ins {
		in := ins[i]
		if in.VehicleID == "" || in.TenantID == "" {
			continue
		}
		at := in.OccurredAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		if err := syncFaultCodesTx(ctx, tx, in.TenantID, in.DeviceID, in.VehicleID, in.Attributes, at); err != nil {
			return err
		}
	}
	return nil
}

func (s *StateStore) applyPositionInTx(ctx context.Context, tx pgx.Tx, in PositionUpdate, syncStatus bool) (prev, next vehicles.Status, err error) {
	if in.VehicleID == "" || in.TenantID == "" {
		return "", "", nil
	}
	at := in.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	motion := vehicles.DeriveMotion(in.SpeedKmh, in.Ignition)
	attrs := []byte("{}")
	if in.Attributes != nil {
		if b, err := json.Marshal(in.Attributes); err == nil && len(b) > 0 && string(b) != "null" {
			attrs = b
		}
	}
	extPower, batteryPct, gsmSignal, satellites, gpsAccuracy, diagAt := diagnosticValues(in.Attributes, at)
	sens := sensorChannelValues(in.Attributes, at)

	override := vehicles.Status("")
	var prevPresence vehicles.Presence
	var hadState bool
	if syncStatus {
		cur, err := getStateTx(ctx, tx, in.TenantID, in.VehicleID)
		if err != nil && !isNotFound(err) {
			return "", "", err
		}
		if err == nil {
			hadState = true
			override = cur.OverrideStatus
			prevPresence = cur.Presence
			prev = vehicles.EffectiveStatus(cur.Presence, cur.Motion, cur.OverrideStatus)
			if cur.LastPositionAt != nil && eventbus.IsStale(*cur.LastPositionAt, at) {
				return prev, prev, nil
			}
		}
	}

	var gotPresence, gotMotion, gotOverride string
	err = tx.QueryRow(ctx, `
		INSERT INTO vehicle_current_state (
			vehicle_id, tenant_id, presence, motion, device_id, lat, lng, speed_kmh, ignition, heading,
			attributes, last_event_at, last_position_at, last_online_at, ext_power, battery_pct, gsm_signal,
			satellites, gps_accuracy_m, diag_updated_at, fuel_level_pct, fuel_level_updated_at,
			temp_c, temp_updated_at, humidity_pct, humidity_updated_at, door_open, door_open_updated_at,
			engine_hours, engine_hours_updated_at, updated_at
		) VALUES ($1,$2,'online',$3,$4,$5,$6,$7,$8,$9,$10,$11,$11,$11,$12,$13,$14,$15,$16,$17,$18,$19,
			$20,$21,$22,$23,$24,$25,$26,$27,now())
		ON CONFLICT (vehicle_id) DO UPDATE SET
			presence = 'online',
			motion = EXCLUDED.motion,
			device_id = EXCLUDED.device_id,
			lat = EXCLUDED.lat,
			lng = EXCLUDED.lng,
			speed_kmh = EXCLUDED.speed_kmh,
			ignition = EXCLUDED.ignition,
			heading = EXCLUDED.heading,
			attributes = EXCLUDED.attributes,
			last_event_at = EXCLUDED.last_event_at,
			last_position_at = EXCLUDED.last_position_at,
			last_online_at = EXCLUDED.last_online_at,
			ext_power = COALESCE(EXCLUDED.ext_power, vehicle_current_state.ext_power),
			battery_pct = COALESCE(EXCLUDED.battery_pct, vehicle_current_state.battery_pct),
			gsm_signal = COALESCE(EXCLUDED.gsm_signal, vehicle_current_state.gsm_signal),
			satellites = COALESCE(EXCLUDED.satellites, vehicle_current_state.satellites),
			gps_accuracy_m = COALESCE(EXCLUDED.gps_accuracy_m, vehicle_current_state.gps_accuracy_m),
			diag_updated_at = COALESCE(EXCLUDED.diag_updated_at, vehicle_current_state.diag_updated_at),
			fuel_level_pct = COALESCE(EXCLUDED.fuel_level_pct, vehicle_current_state.fuel_level_pct),
			fuel_level_updated_at = COALESCE(EXCLUDED.fuel_level_updated_at, vehicle_current_state.fuel_level_updated_at),
			temp_c = COALESCE(EXCLUDED.temp_c, vehicle_current_state.temp_c),
			temp_updated_at = COALESCE(EXCLUDED.temp_updated_at, vehicle_current_state.temp_updated_at),
			humidity_pct = COALESCE(EXCLUDED.humidity_pct, vehicle_current_state.humidity_pct),
			humidity_updated_at = COALESCE(EXCLUDED.humidity_updated_at, vehicle_current_state.humidity_updated_at),
			door_open = COALESCE(EXCLUDED.door_open, vehicle_current_state.door_open),
			door_open_updated_at = COALESCE(EXCLUDED.door_open_updated_at, vehicle_current_state.door_open_updated_at),
			engine_hours = COALESCE(EXCLUDED.engine_hours, vehicle_current_state.engine_hours),
			engine_hours_updated_at = COALESCE(EXCLUDED.engine_hours_updated_at, vehicle_current_state.engine_hours_updated_at),
			updated_at = now()
		WHERE vehicle_current_state.last_position_at IS NULL
		   OR EXCLUDED.last_position_at > vehicle_current_state.last_position_at
		RETURNING presence, motion, COALESCE(override_status, '')`,
		in.VehicleID, in.TenantID, motion, in.DeviceID, in.Lat, in.Lng, in.SpeedKmh, in.Ignition, in.Heading, attrs, at,
		extPower, batteryPct, gsmSignal, satellites, gpsAccuracy, diagAt,
		sens.fuelPct, sens.fuelAt, sens.tempC, sens.tempAt, sens.humidityPct, sens.humidityAt,
		sens.doorOpen, sens.doorAt, sens.engineHours, sens.hoursAt,
	).Scan(&gotPresence, &gotMotion, &gotOverride)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Conflict WHERE rejected (stale race): leave state unchanged.
			return prev, prev, nil
		}
		return "", "", err
	}
	if gotOverride != "" {
		override = vehicles.Status(gotOverride)
	}
	next = vehicles.EffectiveStatus(vehicles.Presence(gotPresence), vehicles.Motion(gotMotion), override)

	// Write-light timeline: record presence → online when recovering from silent/offline.
	if syncStatus && (!hadState || prevPresence != vehicles.PresenceOnline) {
		kind, summary := presenceDiagnosticKind(vehicles.PresenceOnline)
		if err := insertDiagnosticEventTx(ctx, tx, in.TenantID, in.DeviceID, in.VehicleID, kind, summary, at, map[string]any{
			"from": string(prevPresence), "to": "online",
		}); err != nil {
			return "", "", err
		}
	}

	if err := syncFaultCodesTx(ctx, tx, in.TenantID, in.DeviceID, in.VehicleID, in.Attributes, at); err != nil {
		return "", "", err
	}

	if !syncStatus || prev == next {
		return prev, next, nil
	}
	if err := syncVehicleStatusTx(ctx, tx, in.TenantID, in.VehicleID, next); err != nil {
		return "", "", err
	}
	return prev, next, nil
}

// UpsertPresence applies device.online / device.offline to current-state.
func (s *StateStore) UpsertPresence(ctx context.Context, tenantID, vehicleID string, online bool, at time.Time) (prev, next vehicles.Status, err error) {
	if vehicleID == "" || tenantID == "" {
		return "", "", nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	presence := vehicles.PresenceOffline
	if online {
		presence = vehicles.PresenceOnline
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevPresence vehicles.Presence
	var deviceID string
	cur, err := getStateTx(ctx, tx, tenantID, vehicleID)
	if err != nil && !isNotFound(err) {
		return "", "", err
	}
	if err == nil {
		prevPresence = cur.Presence
		deviceID = cur.DeviceID
		prev = vehicles.EffectiveStatus(cur.Presence, cur.Motion, cur.OverrideStatus)
		if cur.LastEventAt != nil && eventbus.IsStale(*cur.LastEventAt, at) {
			return prev, prev, nil
		}
	}

	motion := vehicles.MotionParked
	if err == nil {
		motion = cur.Motion
	}

	if online {
		_, err = tx.Exec(ctx, `
			INSERT INTO vehicle_current_state (
				vehicle_id, tenant_id, presence, motion, last_event_at, last_online_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$5,now())
			ON CONFLICT (vehicle_id) DO UPDATE SET
				presence = EXCLUDED.presence,
				last_event_at = EXCLUDED.last_event_at,
				last_online_at = EXCLUDED.last_online_at,
				updated_at = now()
			WHERE vehicle_current_state.last_event_at IS NULL
			   OR EXCLUDED.last_event_at > vehicle_current_state.last_event_at`,
			vehicleID, tenantID, presence, motion, at)
	} else {
		_, err = tx.Exec(ctx, `
			INSERT INTO vehicle_current_state (
				vehicle_id, tenant_id, presence, motion, last_event_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,now())
			ON CONFLICT (vehicle_id) DO UPDATE SET
				presence = EXCLUDED.presence,
				last_event_at = EXCLUDED.last_event_at,
				updated_at = now()
			WHERE vehicle_current_state.last_event_at IS NULL
			   OR EXCLUDED.last_event_at > vehicle_current_state.last_event_at`,
			vehicleID, tenantID, presence, motion, at)
	}
	if err != nil {
		return "", "", err
	}

	cur, err = getStateTx(ctx, tx, tenantID, vehicleID)
	if err != nil {
		return "", "", err
	}
	if deviceID == "" {
		deviceID = cur.DeviceID
	}
	next = vehicles.EffectiveStatus(cur.Presence, cur.Motion, cur.OverrideStatus)
	if prevPresence != cur.Presence {
		kind, summary := presenceDiagnosticKind(cur.Presence)
		if err := insertDiagnosticEventTx(ctx, tx, tenantID, deviceID, vehicleID, kind, summary, at, map[string]any{
			"from": string(prevPresence), "to": string(cur.Presence),
		}); err != nil {
			return "", "", err
		}
	}
	if err := syncVehicleStatusTx(ctx, tx, tenantID, vehicleID, next); err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return prev, next, nil
}

// SetOverride sets or clears a manual maintenance/critical override.
func (s *StateStore) SetOverride(ctx context.Context, tenantID, vehicleID string, override vehicles.Status) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO vehicle_current_state (vehicle_id, tenant_id, override_status, updated_at)
		VALUES ($1,$2,$3,now())
		ON CONFLICT (vehicle_id) DO UPDATE SET
			override_status = EXCLUDED.override_status,
			updated_at = now()`, vehicleID, tenantID, string(override))
	if err != nil {
		return err
	}
	cur, err := getStateTx(ctx, tx, tenantID, vehicleID)
	if err != nil {
		return err
	}
	next := vehicles.EffectiveStatus(cur.Presence, cur.Motion, cur.OverrideStatus)
	if err := syncVehicleStatusTx(ctx, tx, tenantID, vehicleID, next); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SyncVehicleStatus mirrors EffectiveStatus from vehicle_current_state onto vehicles.status
// for rows that drifted (ingest no longer updates vehicles.status on every motion tick).
func (s *StateStore) SyncVehicleStatus(ctx context.Context, limit int) (int64, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT vcs.vehicle_id, vcs.tenant_id, vcs.presence, vcs.motion, COALESCE(vcs.override_status, '')
		FROM vehicle_current_state vcs
		INNER JOIN vehicles v ON v.id = vcs.vehicle_id AND v.tenant_id = vcs.tenant_id
		WHERE v.status IS DISTINCT FROM (
			CASE
				WHEN vcs.override_status IN ('maintenance', 'critical') THEN vcs.override_status
				WHEN vcs.presence IN ('offline', 'stale') THEN 'offline'
				WHEN vcs.motion = 'moving' THEN 'moving'
				WHEN vcs.motion = 'idling' THEN 'idling'
				WHEN vcs.motion = 'parked' THEN 'parked'
				ELSE 'offline'
			END
		)
		LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var n int64
	for rows.Next() {
		var vehicleID, tenantID, presence, motion, override string
		if err := rows.Scan(&vehicleID, &tenantID, &presence, &motion, &override); err != nil {
			return n, err
		}
		status := vehicles.EffectiveStatus(vehicles.Presence(presence), vehicles.Motion(motion), vehicles.Status(override))
		tag, err := s.Pool.Exec(ctx, `
			UPDATE vehicles SET status=$3, updated_at=now()
			WHERE id=$1 AND tenant_id=$2 AND status IS DISTINCT FROM $3`,
			vehicleID, tenantID, status)
		if err != nil {
			return n, err
		}
		n += tag.RowsAffected()
	}
	return n, rows.Err()
}

// MarkStale flips online → stale when the row has not been updated past stale_after.
// Uses updated_at (server-side last write), not device fix time.
func (s *StateStore) MarkStale(ctx context.Context) (int64, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		UPDATE vehicle_current_state
		SET presence = 'stale', updated_at = now()
		WHERE presence = 'online'
		  AND updated_at + stale_after < now()
		RETURNING vehicle_id, tenant_id, COALESCE(device_id, ''), motion, override_status`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type hit struct {
		vehicleID, tenantID, deviceID string
		motion                        vehicles.Motion
		override                      vehicles.Status
	}
	var hits []hit
	for rows.Next() {
		var h hit
		if err := rows.Scan(&h.vehicleID, &h.tenantID, &h.deviceID, &h.motion, &h.override); err != nil {
			return 0, err
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	kind, summary := presenceDiagnosticKind(vehicles.PresenceStale)
	for _, h := range hits {
		status := vehicles.EffectiveStatus(vehicles.PresenceStale, h.motion, h.override)
		if err := syncVehicleStatusTx(ctx, tx, h.tenantID, h.vehicleID, status); err != nil {
			return 0, err
		}
		if err := insertDiagnosticEventTx(ctx, tx, h.tenantID, h.deviceID, h.vehicleID, kind, summary, now, map[string]any{
			"from": "online", "to": "stale",
		}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int64(len(hits)), nil
}

// ListByTenant returns current-state rows for a tenant (for API enrichment).
func (s *StateStore) ListByTenant(ctx context.Context, tenantID string) ([]vehicles.CurrentState, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT vehicle_id, tenant_id, presence, motion, device_id, lat, lng, speed_kmh, ignition, heading,
		       attributes, last_event_at, last_position_at, last_online_at,
		       EXTRACT(EPOCH FROM stale_after), override_status, updated_at
		FROM vehicle_current_state WHERE tenant_id=$1`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]vehicles.CurrentState, 0)
	for rows.Next() {
		st, err := scanCurrentState(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// ListLatest returns live fixes from vehicle_current_state (not positions DISTINCT ON).
func (s *StateStore) ListLatest(ctx context.Context, tenantID string, limit int) ([]telemetry.Position, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT vehicle_id, tenant_id, device_id, lat, lng, speed_kmh, heading, ignition,
		       attributes, last_position_at, updated_at
		FROM vehicle_current_state
		WHERE tenant_id=$1 AND lat IS NOT NULL AND lng IS NOT NULL
		ORDER BY last_position_at DESC NULLS LAST
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]telemetry.Position, 0)
	for rows.Next() {
		p, err := scanLivePosition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LatestForVehicle returns the live fix for one vehicle from vehicle_current_state.
func (s *StateStore) LatestForVehicle(ctx context.Context, tenantID, vehicleID string) (telemetry.Position, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT vehicle_id, tenant_id, device_id, lat, lng, speed_kmh, heading, ignition,
		       attributes, last_position_at, updated_at
		FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2 AND lat IS NOT NULL AND lng IS NOT NULL`,
		tenantID, vehicleID)
	p, err := scanLivePosition(row)
	if err != nil {
		return telemetry.Position{}, apperr.NotFound("position")
	}
	return p, nil
}

type livePositionScanner interface {
	Scan(dest ...any) error
}

func scanLivePosition(row livePositionScanner) (telemetry.Position, error) {
	var p telemetry.Position
	var attrs []byte
	var ign *bool
	var lastPos, updated *time.Time
	if err := row.Scan(&p.VehicleID, &p.TenantID, &p.DeviceID, &p.Lat, &p.Lng, &p.SpeedKmh, &p.Heading, &ign,
		&attrs, &lastPos, &updated); err != nil {
		return telemetry.Position{}, err
	}
	p.Ignition = ign
	_ = json.Unmarshal(attrs, &p.Attributes)
	p.ID = "vcs:" + p.VehicleID
	if lastPos != nil {
		p.RecordedAt = *lastPos
	}
	if updated != nil {
		p.ReceivedAt = *updated
	}
	return p, nil
}

// ResolveVehicleID finds the vehicle linked to a device (devices.vehicle_id or vehicles.device_id).
func (s *StateStore) ResolveVehicleID(ctx context.Context, tenantID, deviceID string) (string, error) {
	if deviceID == "" {
		return "", nil
	}
	var id string
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(d.vehicle_id,''), (
			SELECT v.id FROM vehicles v WHERE v.tenant_id=$1 AND v.device_id=$2 LIMIT 1
		), '')
		FROM devices d
		WHERE d.id=$2 AND d.tenant_id=$1`, tenantID, deviceID).Scan(&id)
	if err != nil {
		err = s.Pool.QueryRow(ctx, `
			SELECT id FROM vehicles WHERE tenant_id=$1 AND device_id=$2 LIMIT 1`, tenantID, deviceID).Scan(&id)
		if err != nil {
			return "", nil
		}
	}
	return id, nil
}

func syncVehicleStatusTx(ctx context.Context, tx pgx.Tx, tenantID, vehicleID string, status vehicles.Status) error {
	_, err := tx.Exec(ctx, `
		UPDATE vehicles SET status=$3, updated_at=now()
		WHERE id=$1 AND tenant_id=$2 AND status IS DISTINCT FROM $3`, vehicleID, tenantID, status)
	return err
}

func getState(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, tenantID, vehicleID string) (vehicles.CurrentState, error) {
	row := q.QueryRow(ctx, `
		SELECT vehicle_id, tenant_id, presence, motion, device_id, lat, lng, speed_kmh, ignition, heading,
		       attributes, last_event_at, last_position_at, last_online_at,
		       EXTRACT(EPOCH FROM stale_after), override_status, updated_at
		FROM vehicle_current_state WHERE vehicle_id=$1 AND tenant_id=$2`, vehicleID, tenantID)
	st, err := scanCurrentState(row)
	if err != nil {
		return vehicles.CurrentState{}, apperr.NotFound("vehicle_current_state")
	}
	return st, nil
}

type stateScanner interface {
	Scan(dest ...any) error
}

func scanCurrentState(row stateScanner) (vehicles.CurrentState, error) {
	var st vehicles.CurrentState
	var staleSecs float64
	var override string
	var attrs []byte
	var lat, lng *float64
	var ign *bool
	var lastEvent, lastPos, lastOnline *time.Time
	if err := row.Scan(&st.VehicleID, &st.TenantID, &st.Presence, &st.Motion, &st.DeviceID, &lat, &lng, &st.SpeedKmh, &ign, &st.Heading,
		&attrs, &lastEvent, &lastPos, &lastOnline, &staleSecs, &override, &st.UpdatedAt); err != nil {
		return vehicles.CurrentState{}, err
	}
	st.Lat, st.Lng, st.Ignition = lat, lng, ign
	st.LastEventAt, st.LastPositionAt, st.LastOnlineAt = lastEvent, lastPos, lastOnline
	st.StaleAfter = time.Duration(staleSecs * float64(time.Second))
	st.OverrideStatus = vehicles.Status(override)
	_ = json.Unmarshal(attrs, &st.Attributes)
	return st, nil
}

func getStateTx(ctx context.Context, tx pgx.Tx, tenantID, vehicleID string) (vehicles.CurrentState, error) {
	return getState(ctx, tx, tenantID, vehicleID)
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*apperr.Error)
	return ok && e.Code == apperr.CodeNotFound
}
