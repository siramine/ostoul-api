package telemetry

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

// Config for the OsmAnd telemetry engine.
type Config struct {
	Interval    time.Duration
	OsmAndURL   string
	Workers     int
	Heavy       bool
	// ParkedRatio forces that fraction of devices onto the parked profile (0–1).
	// Used for TSO S5 storage proofs (~0.6 ≈ plan D6 stationary mix). 0 = seed/load mix.
	ParkedRatio float64
	OSRMURL     string
	OSRMTimeout time.Duration
	OSRMProfile string
}

// Engine loads seed devices and posts OsmAnd positions to Traccar.
type Engine struct {
	log     *slog.Logger
	pool    *pgxpool.Pool
	cfg     Config
	client  *http.Client
	router  *osrmRouter
	devices []*Device
	byVeh   map[string]*Device
}

// NewEngine builds a telemetry engine (call Start after Load).
func NewEngine(log *slog.Logger, pool *pgxpool.Pool, cfg Config) *Engine {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Second
	}
	if cfg.OsmAndURL == "" {
		cfg.OsmAndURL = "http://localhost:5055"
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 16
	}
	transport := &http.Transport{
		MaxIdleConns: 256, MaxIdleConnsPerHost: 128, MaxConnsPerHost: 128, IdleConnTimeout: 90 * time.Second,
	}
	return &Engine{
		log: log, pool: pool, cfg: cfg,
		client: &http.Client{Timeout: 15 * time.Second, Transport: transport},
		byVeh:  map[string]*Device{},
	}
}

// LoadDevices reads seed hardware devices from Postgres (mapping only — destinations come from missions/HTTP).
func (e *Engine) LoadDevices(ctx context.Context) error {
	devices, err := loadDevices(ctx, e.pool)
	if err != nil {
		return err
	}
	e.devices = devices
	e.byVeh = map[string]*Device{}
	for _, d := range devices {
		if d.VehicleID != "" {
			e.byVeh[d.VehicleID] = d
		}
	}
	applyParkedRatio(e.devices, e.cfg.ParkedRatio)
	if e.cfg.ParkedRatio > 0 {
		parked := 0
		for _, d := range e.devices {
			if strings.EqualFold(d.Profile, "parked") {
				parked++
			}
		}
		e.log.Info("parked ratio applied", "ratio", e.cfg.ParkedRatio, "parked", parked, "total", len(e.devices))
	}
	timeout := e.cfg.OSRMTimeout
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	e.router = newOSRMRouter(e.cfg.OSRMURL, timeout, e.cfg.OSRMProfile)
	return nil
}

// applyParkedRatio sets Profile=parked for a stable fraction of devices (by vehicle id hash).
func applyParkedRatio(devices []*Device, ratio float64) {
	if ratio <= 0 || len(devices) == 0 {
		return
	}
	if ratio > 1 {
		ratio = 1
	}
	parked, moving := 0, 0
	for _, d := range devices {
		switch strings.ToLower(d.Profile) {
		case "maintenance", "critical", "offline":
			// keep seed specials
			continue
		}
		// Hash bucket 0..9999 → park if below ratio*10000
		if float64(fnv32(d.VehicleID)%10000) < ratio*10000 {
			d.Profile = "parked"
			d.SpeedKmh = 0
			d.Ignition = false
			parked++
		} else {
			moving++
		}
	}
	_ = parked
	_ = moving
}

// Devices returns the loaded device list.
func (e *Engine) Devices() []*Device { return e.devices }

// SetMission assigns a stop sequence to a vehicle (job/waste/school aware).
func (e *Engine) SetMission(vehicleID string, m *Mission) {
	if d, ok := e.byVeh[vehicleID]; ok {
		d.SetMission(m)
		e.log.Info("mission set", "vehicle", vehicleID, "waypoints", len(m.Waypoints), "dwellSec", m.DwellSec)
	}
}

// ClearMission clears scripted routing for a vehicle.
func (e *Engine) ClearMission(vehicleID string) {
	if d, ok := e.byVeh[vehicleID]; ok {
		d.SetMission(nil)
	}
}

// SyncMappings ensures Traccar device IDs exist.
func (e *Engine) SyncMappings(ctx context.Context, cfg config.Config) (int, error) {
	return simfixture.SyncTraccarDevices(ctx, e.pool, cfg)
}

// Run ticks until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) {
	e.log.Info("telemetry started",
		"devices", len(e.devices),
		"interval", e.cfg.Interval.String(),
		"osmand", e.cfg.OsmAndURL,
		"osrm", e.cfg.OSRMURL,
		"roadFollow", e.router != nil,
		"parkedRatio", e.cfg.ParkedRatio,
	)
	ticker := time.NewTicker(e.cfg.Interval)
	defer ticker.Stop()
	e.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			e.log.Info("telemetry stopped")
			return
		case <-ticker.C:
			e.tick(ctx)
		}
	}
}

func (e *Engine) tick(ctx context.Context) {
	now := time.Now().UTC()
	started := time.Now()
	for _, d := range e.devices {
		advance(ctx, d, e.cfg.Interval, now, e.router)
	}
	var okOsm, fail atomic.Int64
	sendOne := func(d *Device) {
		if err := sendOsmAnd(ctx, e.client, e.cfg.OsmAndURL, d, now); err != nil {
			e.log.Debug("osmand", "imei", d.IMEI, "err", err)
			fail.Add(1)
		} else {
			okOsm.Add(1)
		}
	}
	usePool := e.cfg.Heavy || len(e.devices) > 32
	if !usePool || e.cfg.Workers <= 1 {
		for _, d := range e.devices {
			sendOne(d)
		}
	} else {
		jobs := make(chan *Device, e.cfg.Workers*2)
		var wg sync.WaitGroup
		nWorkers := e.cfg.Workers
		if nWorkers > len(e.devices) {
			nWorkers = len(e.devices)
		}
		for i := 0; i < nWorkers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for d := range jobs {
					sendOne(d)
				}
			}()
		}
		for _, d := range e.devices {
			jobs <- d
		}
		close(jobs)
		wg.Wait()
	}
	e.log.Info("tick",
		"devices", len(e.devices),
		"osmand_ok", okOsm.Load(),
		"failures", fail.Load(),
		"elapsed", time.Since(started).Round(time.Millisecond).String(),
	)
}

func loadDevices(ctx context.Context, pool *pgxpool.Pool) ([]*Device, error) {
	coldSet, err := loadColdChainVehicles(ctx, pool)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, COALESCE(d.vehicle_id, ''), COALESCE(v.plate, ''),
		       COALESCE(v.status, 'moving'),
		       d.imei, d.serial, COALESCE(m.traccar_device_id, ''),
		       COALESCE(p.lat, vcs.lat, 33.57), COALESCE(p.lng, vcs.lng, -7.59),
		       COALESCE(p.speed_kmh, vcs.speed_kmh, 0), COALESCE(p.heading, vcs.heading, 90),
		       COALESCE(p.altitude_m, 40),
		       COALESCE(p.ignition, vcs.ignition, false),
		       COALESCE((p.attributes->>'fuel')::float8, vcs.fuel_level_pct, 50),
		       COALESCE((p.attributes->>'odometer')::float8, 50000),
		       COALESCE((p.attributes->>'temp')::float8, (p.attributes->>'tempC')::float8, (p.attributes->>'temperature')::float8, vcs.temp_c),
		       COALESCE((p.attributes->>'humidity')::float8, (p.attributes->>'humidity_pct')::float8, vcs.humidity_pct),
		       COALESCE((p.attributes->>'engineHours')::float8, (p.attributes->>'engine_hours')::float8, vcs.engine_hours)
		FROM devices d
		LEFT JOIN device_mappings m ON m.ostoul_device_id = d.id
		LEFT JOIN vehicles v ON v.id = d.vehicle_id
		LEFT JOIN vehicle_current_state vcs ON vcs.vehicle_id = d.vehicle_id
		LEFT JOIN LATERAL (
			SELECT lat, lng, speed_kmh, heading, altitude_m, ignition, attributes
			FROM positions
			WHERE device_id = d.id
			ORDER BY recorded_at DESC
			LIMIT 1
		) p ON true
		WHERE d.id LIKE 'seed_%' AND COALESCE(d.kind, 'hardware') = 'hardware'
		  AND COALESCE(d.vehicle_id, '') <> ''
		ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]*Device, 0)
	baseSeq := time.Now().Unix()%1_000_000 + 1
	i := int64(0)
	for rows.Next() {
		var d Device
		var status string
		var tempAttr, humAttr, hoursAttr *float64
		if err := rows.Scan(
			&d.OstoulDeviceID, &d.VehicleID, &d.Plate, &status,
			&d.IMEI, &d.Serial, &d.TraccarDeviceID,
			&d.Lat, &d.Lng, &d.SpeedKmh, &d.Heading, &d.AltitudeM,
			&d.Ignition, &d.FuelPct, &d.OdometerKm,
			&tempAttr, &humAttr, &hoursAttr,
		); err != nil {
			return nil, err
		}
		d.Profile = seedSimProfile(d.VehicleID, d.OstoulDeviceID, status)
		d.Vertical = simfixture.VerticalOf(d.VehicleID)
		d.BatteryPct = 55 + float64(i%40)
		d.Sat = 8 + int(i%5)
		d.PosSeq = baseSeq + i*1000
		if (d.Profile == "moving" || d.Profile == "critical") && d.SpeedKmh < 15 {
			d.SpeedKmh = 45 + float64(i%40)
		}
		if coldSet[d.VehicleID] {
			applyColdChainSim(&d, tempAttr, humAttr)
		}
		if hoursAttr != nil {
			d.EngineHours = *hoursAttr
			d.HasEngineH = true
		} else if seedHasEngineHours(d.VehicleID) {
			d.EngineHours = 8200 + float64(i)*37.5
			d.HasEngineH = true
		}
		d.FaultCodes = seedFaultCodes(d.VehicleID)
		i++
		out = append(out, &d)
	}
	return out, rows.Err()
}

func loadColdChainVehicles(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	out := map[string]bool{}
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT vehicle_id FROM coldchain_channels
		WHERE tenant_id = 'org_atlas' AND enabled AND vehicle_id LIKE 'seed_%'`)
	if err != nil {
		if strings.Contains(err.Error(), "coldchain_channels") {
			for _, id := range []string{simfixture.VehColdChilled, simfixture.VehColdFrozen} {
				out[id] = true
			}
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		out[simfixture.VehColdChilled] = true
		out[simfixture.VehColdFrozen] = true
	}
	return out, nil
}

func advance(ctx context.Context, d *Device, dt time.Duration, now time.Time, router *osrmRouter) {
	d.PosSeq++
	m := d.snapshotMission()
	forceExcursion := m != nil && m.Excursion
	if m != nil && m.ForceOffline {
		d.Profile = "offline"
	}

	hours := dt.Hours()
	if hours <= 0 {
		hours = 5.0 / 3600.0
	}

	// Mission dwell / waypoint progression.
	if m != nil && m.WaypointIdx < len(m.Waypoints) {
		wp := m.Waypoints[m.WaypointIdx]
		dist := haversineKm(LatLng{d.Lat, d.Lng}, wp)
		if !m.DwellingUntil.IsZero() && now.Before(m.DwellingUntil) {
			d.SpeedKmh = 0
			d.Ignition = true
			d.route = nil
			advanceColdChain(d, now, forceExcursion)
			return
		}
		if !m.DwellingUntil.IsZero() && !now.Before(m.DwellingUntil) {
			d.updateMission(func(mm *Mission) {
				mm.WaypointIdx++
				mm.DwellingUntil = time.Time{}
			})
			d.route = nil
			m = d.snapshotMission()
		} else if dist < 0.08 { // ~80m
			dwell := m.DwellSec
			if dwell <= 0 {
				dwell = 50
			}
			d.updateMission(func(mm *Mission) {
				mm.DwellingUntil = now.Add(time.Duration(dwell) * time.Second)
			})
			d.SpeedKmh = 0
			d.Ignition = true
			d.route = nil
			advanceColdChain(d, now, forceExcursion)
			return
		} else {
			d.Profile = "moving"
		}
	}

	status := strings.ToLower(d.Profile)
	switch status {
	case "offline":
		d.SpeedKmh = 0
		d.Ignition = false
		d.route = nil
		d.Lat += (rand.Float64() - 0.5) * 0.00002
		d.Lng += (rand.Float64() - 0.5) * 0.00002
		d.BatteryPct = math.Max(5, d.BatteryPct-0.002)
		d.Sat = 3 + rand.Intn(3)
	case "parked", "maintenance":
		d.SpeedKmh = 0
		d.Ignition = status == "maintenance"
		d.route = nil
		d.Lat += (rand.Float64() - 0.5) * 0.00001
		d.Lng += (rand.Float64() - 0.5) * 0.00001
		d.BatteryPct = math.Min(100, d.BatteryPct+0.01)
		d.Sat = 6 + rand.Intn(4)
	case "idling":
		d.SpeedKmh = rand.Float64() * 1.5
		d.Ignition = true
		d.route = nil
		d.Lat += (rand.Float64() - 0.5) * 0.00003
		d.Lng += (rand.Float64() - 0.5) * 0.00003
		d.Heading = math.Mod(d.Heading+float64(rand.Intn(5)-2)+360, 360)
		d.BatteryPct = math.Max(20, d.BatteryPct-0.01)
		d.FuelPct = math.Max(5, d.FuelPct-0.002)
		d.Sat = 8 + rand.Intn(5)
	default:
		target := d.SpeedKmh
		if target < 20 {
			target = 45 + rand.Float64()*35
		}
		d.SpeedKmh = clamp(target+(rand.Float64()-0.5)*8, 15, 110)
		if status == "critical" {
			d.SpeedKmh = clamp(d.SpeedKmh+15, 40, 130)
		}
		d.Ignition = true
		distKm := d.SpeedKmh * hours
		if router != nil {
			d.ensureRoute(ctx, router, now)
			if d.stepAlongRoute(distKm) {
				d.Lat += (rand.Float64() - 0.5) * 0.00002
				d.Lng += (rand.Float64() - 0.5) * 0.00002
			} else {
				d.Heading = math.Mod(d.Heading+(rand.Float64()-0.5)*18+360, 360)
				d.Lat, d.Lng = destination(d.Lat, d.Lng, d.Heading, distKm)
			}
		} else {
			to := pickDestination(d, LatLng{d.Lat, d.Lng})
			br := bearingDeg(LatLng{d.Lat, d.Lng}, to)
			d.Heading = br
			d.Lat, d.Lng = destination(d.Lat, d.Lng, br, distKm)
		}
		d.OdometerKm += distKm
		d.AltitudeM = clamp(d.AltitudeM+(rand.Float64()-0.5)*3, 5, 250)
		d.BatteryPct = math.Max(15, d.BatteryPct-0.02)
		d.FuelPct = math.Max(5, d.FuelPct-distKm*0.08)
		d.Sat = 9 + rand.Intn(5)
	}

	if d.HasEngineH && d.Ignition {
		d.EngineHours += hours
	}
	advanceColdChain(d, now, forceExcursion)
}

func sendOsmAnd(ctx context.Context, client *http.Client, base string, d *Device, now time.Time) error {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("id", d.IMEI)
	q.Set("lat", fmt.Sprintf("%.6f", d.Lat))
	q.Set("lon", fmt.Sprintf("%.6f", d.Lng))
	q.Set("speed", fmt.Sprintf("%.2f", d.SpeedKmh/1.852))
	q.Set("bearing", fmt.Sprintf("%.1f", d.Heading))
	q.Set("altitude", fmt.Sprintf("%.1f", d.AltitudeM))
	q.Set("accuracy", fmt.Sprintf("%.1f", 3+rand.Float64()*8))
	q.Set("timestamp", strconv.FormatInt(now.Unix(), 10))
	q.Set("batt", fmt.Sprintf("%.0f", d.BatteryPct))
	q.Set("batteryLevel", fmt.Sprintf("%.0f", d.BatteryPct))
	q.Set("sat", strconv.Itoa(d.Sat))
	if d.Ignition {
		q.Set("ignition", "true")
	} else {
		q.Set("ignition", "false")
	}
	q.Set("charge", fmt.Sprintf("%t", d.SpeedKmh < 1 && d.BatteryPct > 80))
	q.Set("fuel", fmt.Sprintf("%.1f", d.FuelPct))
	q.Set("odometer", fmt.Sprintf("%.1f", d.OdometerKm))
	if d.ColdChain {
		q.Set("temp", fmt.Sprintf("%.2f", d.TempC))
		q.Set("humidity", fmt.Sprintf("%.1f", d.HumidityPct))
		if d.DoorOpen {
			q.Set("door", "true")
		} else {
			q.Set("door", "false")
		}
	}
	if d.HasEngineH {
		q.Set("engineHours", fmt.Sprintf("%.2f", d.EngineHours))
	}
	if len(d.FaultCodes) > 0 {
		q.Set("dtcs", strings.Join(d.FaultCodes, ","))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	if res.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			return fmt.Errorf("status %d", res.StatusCode)
		}
		return fmt.Errorf("status %d: %s", res.StatusCode, msg)
	}
	return nil
}

// Env helpers shared with cmd wrappers.
func DurationEnv(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func EnvBool(k string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(k)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func IntEnv(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func FloatEnv(k string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return n
}

func Getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
