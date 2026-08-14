// Command simulate emits realistic device telemetry for seeded fleet vehicles.
// Devices speak OsmAnd to Traccar (:5055) — the same path as real OBD trackers.
// Traccar then forwards positions to Ostoul via its configured webhook.
package main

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
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	devicespg "github.com/ostoul/ostoul-api/internal/devices/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
	"github.com/ostoul/ostoul-api/internal/platform/logx"
	"github.com/ostoul/ostoul-api/internal/traccar"
)

type simDevice struct {
	OstoulDeviceID string
	VehicleID      string
	Plate          string
	// Profile is fixed sim behavior (moving/idling/…), not live vehicles.status.
	Profile         string
	IMEI            string
	Serial          string
	TraccarDeviceID string
	Lat             float64
	Lng             float64
	SpeedKmh        float64
	Heading         float64
	AltitudeM       float64
	Ignition        bool
	BatteryPct      float64
	OdometerKm      float64
	FuelPct         float64
	Sat             int
	PosSeq          int64

	// Vertical sensor state (cold-chain / construction-prep).
	ColdChain   bool
	TempTarget  float64 // setpoint center (°C)
	TempC       float64
	HumidityPct float64
	DoorOpen    bool
	DoorUntil   time.Time
	Excursion   bool // periodically push temp outside threshold
	EngineHours float64
	HasEngineH  bool

	// Optional OSRM road-following (when OSTOUL_SIM_OSRM_URL or OSTOUL_OSRM_URL is set).
	route          *routePath
	routeFailUntil time.Time
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	log := logx.New(cfg.LogLevel)
	slog.SetDefault(log)

	interval := durationEnv("OSTOUL_SIM_INTERVAL", 5*time.Second)
	osmandURL := getenv("OSTOUL_SIM_OSMAND_URL", "http://localhost:5055")
	heavy := envBool("OSTOUL_SIM_HEAVY", false)
	workers := intEnv("OSTOUL_SIM_WORKERS", 64)
	if heavy && workers < 16 {
		workers = 16
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	devices, err := loadDevices(ctx, pool)
	if err != nil {
		log.Error("load devices", "err", err)
		os.Exit(1)
	}
	if len(devices) == 0 {
		log.Error("no seed devices found — run make seed (or make seed-heavy) first")
		os.Exit(1)
	}

	token, err := traccar.ResolveAPIToken(ctx, cfg.Traccar.BaseURL, cfg.Traccar.APIToken, cfg.Traccar.Email, cfg.Traccar.Password, cfg.Env)
	if err != nil {
		log.Error("traccar api access", "err", err)
		os.Exit(1)
	}
	if token != cfg.Traccar.APIToken {
		log.Info("traccar api token resolved via login/bootstrap")
	}
	cfg.Traccar.APIToken = token

	n, err := syncMappings(ctx, pool, cfg)
	if err != nil {
		log.Error("traccar sync failed — OsmAnd rejects unknown devices with HTTP 400", "err", err, "synced", n)
		os.Exit(1)
	}
	if n > 0 {
		log.Info("synced traccar device ids", "count", n)
		devices, _ = loadDevices(ctx, pool)
	}
	unmapped := 0
	for _, d := range devices {
		if d.TraccarDeviceID == "" {
			unmapped++
		}
	}
	if unmapped > 0 {
		log.Error("devices missing traccar mapping after sync", "unmapped", unmapped, "devices", len(devices))
		os.Exit(1)
	}

	transport := &http.Transport{
		MaxIdleConns:        256,
		MaxIdleConnsPerHost: 128,
		MaxConnsPerHost:     128,
		IdleConnTimeout:     90 * time.Second,
	}
	client := &http.Client{Timeout: 15 * time.Second, Transport: transport}
	// Prefer sim-specific URL; fall back to shared OSTOUL_OSRM_URL (R0).
	osrmURL := getenv("OSTOUL_SIM_OSRM_URL", "")
	if osrmURL == "" {
		osrmURL = cfg.OSRM.URL
	}
	osrmTimeout := cfg.OSRM.Timeout
	if osrmTimeout <= 0 {
		osrmTimeout = 4 * time.Second
	}
	// Sim pulls full geometries; prefer at least 4s unless explicitly lower via env.
	if _, set := os.LookupEnv("OSTOUL_OSRM_TIMEOUT"); !set && osrmTimeout < 4*time.Second {
		osrmTimeout = 4 * time.Second
	}
	router := newOSRMRouter(osrmURL, osrmTimeout, cfg.OSRM.Profile)
	log.Info("device simulator started",
		"devices", len(devices),
		"interval", interval.String(),
		"heavy", heavy,
		"workers", workers,
		"protocol", "osmand",
		"osmand", osmandURL,
		"osrm", osrmURL,
		"roadFollow", router != nil,
		"coldChain", countColdChain(devices),
		"engineHours", countEngineHours(devices),
		"targetPosPerSec", float64(len(devices))/interval.Seconds(),
	)
	if router == nil {
		log.Info("road follow off — set OSTOUL_SIM_OSRM_URL or OSTOUL_OSRM_URL after make osrm-build / osrm-up")
	}
	if len(devices) >= 500 && interval <= 5*time.Second {
		log.Info("scale envelope active", "slo", "500 devices @ 5s ≈ 100 pos/s")
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Immediate first tick.
	tick(ctx, log, client, router, devices, interval, osmandURL, heavy, workers)
	for {
		select {
		case <-ctx.Done():
			log.Info("simulator stopped")
			return
		case <-ticker.C:
			tick(ctx, log, client, router, devices, interval, osmandURL, heavy, workers)
		}
	}
}

func tick(
	ctx context.Context,
	log *slog.Logger,
	client *http.Client,
	router *osrmRouter,
	devices []*simDevice,
	interval time.Duration,
	osmandURL string,
	heavy bool,
	workers int,
) {
	now := time.Now().UTC()
	started := time.Now()
	// Advance all devices before OsmAnd IO so motion stays consistent under concurrency.
	for _, d := range devices {
		advance(ctx, d, interval, now, router)
	}

	var okOsm, fail atomic.Int64
	sendOne := func(d *simDevice) {
		if err := sendOsmAnd(ctx, client, osmandURL, d, now); err != nil {
			log.Debug("osmand", "imei", d.IMEI, "err", err)
			fail.Add(1)
		} else {
			okOsm.Add(1)
		}
	}

	usePool := heavy || len(devices) > 32
	if !usePool || workers <= 1 {
		for _, d := range devices {
			sendOne(d)
		}
	} else {
		jobs := make(chan *simDevice, workers*2)
		var wg sync.WaitGroup
		nWorkers := workers
		if nWorkers > len(devices) {
			nWorkers = len(devices)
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
		for _, d := range devices {
			jobs <- d
		}
		close(jobs)
		wg.Wait()
	}

	elapsed := time.Since(started)
	log.Info("tick",
		"devices", len(devices),
		"osmand_ok", okOsm.Load(),
		"failures", fail.Load(),
		"elapsed", elapsed.Round(time.Millisecond).String(),
		"at", now.Format(time.RFC3339),
	)
	if heavy && elapsed > interval {
		log.Warn("tick overran interval — raise OSTOUL_SIM_WORKERS or lower device count",
			"elapsed", elapsed.String(), "interval", interval.String())
	}
}

func loadDevices(ctx context.Context, pool *pgxpool.Pool) ([]*simDevice, error) {
	coldSet, err := loadColdChainVehicles(ctx, pool)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, COALESCE(d.vehicle_id, ''), COALESCE(v.plate, ''),
		       COALESCE(v.status, 'moving'),
		       d.imei, d.serial, COALESCE(m.traccar_device_id, ''),
		       COALESCE(p.lat, 33.57), COALESCE(p.lng, -7.59),
		       COALESCE(p.speed_kmh, 0), COALESCE(p.heading, 90), COALESCE(p.altitude_m, 40),
		       COALESCE(p.ignition, false),
		       COALESCE((p.attributes->>'fuel')::float8, 50),
		       COALESCE((p.attributes->>'odometer')::float8, 50000),
		       COALESCE((p.attributes->>'temp')::float8, (p.attributes->>'tempC')::float8, (p.attributes->>'temperature')::float8),
		       COALESCE((p.attributes->>'humidity')::float8, (p.attributes->>'humidity_pct')::float8),
		       COALESCE((p.attributes->>'engineHours')::float8, (p.attributes->>'engine_hours')::float8)
		FROM devices d
		LEFT JOIN device_mappings m ON m.ostoul_device_id = d.id
		LEFT JOIN vehicles v ON v.id = d.vehicle_id
		LEFT JOIN LATERAL (
			SELECT lat, lng, speed_kmh, heading, altitude_m, ignition, attributes
			FROM positions
			WHERE device_id = d.id
			ORDER BY recorded_at DESC
			LIMIT 1
		) p ON true
		WHERE d.id LIKE 'seed_%' AND COALESCE(d.kind, 'hardware') = 'hardware'
		ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]*simDevice, 0)
	baseSeq := time.Now().Unix()%1_000_000 + 1
	i := int64(0)
	for rows.Next() {
		var d simDevice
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
		d.BatteryPct = 55 + float64(i%40)
		d.Sat = 8 + int(i%5)
		d.PosSeq = baseSeq + i*1000
		// Don't inherit a parked speed of 0 into a moving profile.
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
		// Table may not exist on older DBs — fall back to curated IDs.
		if strings.Contains(err.Error(), "coldchain_channels") {
			for _, id := range []string{"seed_veh_2", "seed_veh_8"} {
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
		for _, id := range []string{"seed_veh_2", "seed_veh_8"} {
			out[id] = true
		}
	}
	return out, nil
}

func applyColdChainSim(d *simDevice, tempAttr, humAttr *float64) {
	d.ColdChain = true
	switch d.VehicleID {
	case "seed_veh_8":
		d.TempTarget = -17.5
	default:
		d.TempTarget = 4.0
	}
	if tempAttr != nil {
		d.TempC = *tempAttr
	} else {
		d.TempC = d.TempTarget
	}
	if humAttr != nil {
		d.HumidityPct = *humAttr
	} else if d.TempTarget < 0 {
		d.HumidityPct = 38
	} else {
		d.HumidityPct = 62
	}
	d.DoorOpen = false
}

func seedHasEngineHours(vehicleID string) bool {
	switch vehicleID {
	case "seed_veh_3", "seed_veh_5", "seed_veh_6", "seed_veh_8":
		return true
	default:
		return false
	}
}

func countColdChain(devices []*simDevice) int {
	n := 0
	for _, d := range devices {
		if d.ColdChain {
			n++
		}
	}
	return n
}

func countEngineHours(devices []*simDevice) int {
	n := 0
	for _, d := range devices {
		if d.HasEngineH {
			n++
		}
	}
	return n
}

// seedSimProfile picks fixed simulator behavior.
// Live vehicles.status is telemetry-derived (and reset to offline), so only
// manual overrides (maintenance/critical) are read from status; everything else
// uses curated IDs or a deterministic load mix.
func seedSimProfile(vehicleID, deviceID, status string) string {
	st := strings.ToLower(strings.TrimSpace(status))
	switch st {
	case "maintenance", "critical":
		return st
	}
	profiles := map[string]string{
		"seed_veh_1": "moving",
		"seed_veh_2": "moving",
		"seed_veh_3": "idling",
		"seed_veh_4": "parked",
		"seed_veh_5": "offline",
		"seed_veh_6": "maintenance",
		"seed_veh_7": "critical",
		"seed_veh_8": "moving",
	}
	if p, ok := profiles[vehicleID]; ok {
		return p
	}
	if strings.HasPrefix(deviceID, "seed_dev_") {
		n := strings.TrimPrefix(deviceID, "seed_dev_")
		if p, ok := profiles["seed_veh_"+n]; ok {
			return p
		}
	}
	return loadMixProfile(vehicleID)
}

// loadMixProfile mirrors seed applyLoadStatuses proportions (~mostly moving).
func loadMixProfile(vehicleID string) string {
	h := fnv32(vehicleID)
	switch h % 100 {
	case 0, 1, 2, 3, 4: // ~5% parked
		return "parked"
	case 5, 6: // ~2% idling
		return "idling"
	case 7: // ~1% offline (rare heartbeat)
		return "offline"
	default:
		return "moving"
	}
}

func fnv32(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func syncMappings(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) (int, error) {
	mapper := &devicespg.Mapper{Pool: pool}
	httpClient := traccar.NewHTTPCommandClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	svc := &devicespg.DeviceService{
		Repo:     &devicespg.DeviceRepo{Pool: pool},
		Mapper:   mapper,
		Commands: &traccar.DeviceCommands{Mapper: mapper, Client: httpClient, Devices: httpClient},
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.tenant_id FROM devices d
		WHERE d.id LIKE 'seed_%' AND COALESCE(d.kind, 'hardware') = 'hardware'
		ORDER BY d.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type item struct{ id, tenant string }
	var list []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.tenant); err != nil {
			return 0, err
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	workers := intEnv("OSTOUL_SIM_SYNC_WORKERS", 8)
	if workers > len(list) {
		workers = len(list)
	}
	if workers < 1 {
		return 0, nil
	}
	jobs := make(chan item, len(list))
	var synced atomic.Int64
	var once sync.Once
	var firstErr error
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				if _, err := svc.EnsureMapping(ctx, it.tenant, it.id); err != nil {
					once.Do(func() { firstErr = fmt.Errorf("%s: %w", it.id, err) })
					continue
				}
				synced.Add(1)
			}
		}()
	}
	for _, it := range list {
		jobs <- it
	}
	close(jobs)
	wg.Wait()
	return int(synced.Load()), firstErr
}

func advance(ctx context.Context, d *simDevice, dt time.Duration, now time.Time, router *osrmRouter) {
	d.PosSeq++
	status := strings.ToLower(d.Profile)
	hours := dt.Hours()
	if hours <= 0 {
		hours = 5.0 / 3600.0
	}

	switch status {
	case "offline":
		// Rare heartbeat: mostly silent motion-wise.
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
		d.BatteryPct = math.Min(100, d.BatteryPct+0.01) // plugged / resting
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
	default: // moving, critical, …
		target := d.SpeedKmh
		if target < 20 {
			target = 45 + rand.Float64()*35
		}
		d.SpeedKmh = clamp(target+(rand.Float64()-0.5)*8, 15, 110)
		if status == "critical" {
			d.SpeedKmh = clamp(d.SpeedKmh+15, 40, 130) // overspeed-ish for alerts
		}
		d.Ignition = true
		distKm := d.SpeedKmh * hours
		if router != nil {
			d.ensureRoute(ctx, router, now)
			if d.stepAlongRoute(distKm) {
				// GPS jitter on the road polyline.
				d.Lat += (rand.Float64() - 0.5) * 0.00002
				d.Lng += (rand.Float64() - 0.5) * 0.00002
			} else {
				// OSRM unavailable / between routes — keep prior synthetic motion.
				d.Heading = math.Mod(d.Heading+(rand.Float64()-0.5)*18+360, 360)
				d.Lat, d.Lng = destination(d.Lat, d.Lng, d.Heading, distKm)
			}
		} else {
			d.Heading = math.Mod(d.Heading+(rand.Float64()-0.5)*18+360, 360)
			d.Lat, d.Lng = destination(d.Lat, d.Lng, d.Heading, distKm)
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
	advanceColdChain(d, now)
}

func advanceColdChain(d *simDevice, now time.Time) {
	if !d.ColdChain {
		return
	}
	// Occasional door-open windows (delivery stops).
	if d.DoorOpen && now.After(d.DoorUntil) {
		d.DoorOpen = false
	}
	if !d.DoorOpen && rand.Float64() < 0.02 {
		d.DoorOpen = true
		d.DoorUntil = now.Add(time.Duration(20+rand.Intn(40)) * time.Second)
	}
	// Brief out-of-range bursts so excursion worker can open alerts locally.
	if !d.Excursion && rand.Float64() < 0.015 {
		d.Excursion = true
	} else if d.Excursion && rand.Float64() < 0.08 {
		d.Excursion = false
	}

	target := d.TempTarget
	if d.DoorOpen {
		if target < 0 {
			target += 4
		} else {
			target += 3
		}
	}
	if d.Excursion {
		if target < 0 {
			target = -12 // above frozen max (-15)
		} else {
			target = 11 // above chilled max (8)
		}
	}
	d.TempC += (target - d.TempC) * 0.25
	d.TempC += (rand.Float64() - 0.5) * 0.15
	d.HumidityPct = clamp(d.HumidityPct+(rand.Float64()-0.5)*1.2, 15, 90)
}

func sendOsmAnd(ctx context.Context, client *http.Client, base string, d *simDevice, now time.Time) error {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("id", d.IMEI)
	q.Set("lat", fmt.Sprintf("%.6f", d.Lat))
	q.Set("lon", fmt.Sprintf("%.6f", d.Lng))
	// OsmAnd / Traccar: speed in knots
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
	// Fleet-wide fuel / odometer (W7 + rental mileage).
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

func destination(lat, lng, bearingDeg, distKm float64) (float64, float64) {
	const r = 6371.0
	br := bearingDeg * math.Pi / 180
	lat1 := lat * math.Pi / 180
	lng1 := lng * math.Pi / 180
	ang := distKm / r
	lat2 := math.Asin(math.Sin(lat1)*math.Cos(ang) + math.Cos(lat1)*math.Sin(ang)*math.Cos(br))
	lng2 := lng1 + math.Atan2(math.Sin(br)*math.Sin(ang)*math.Cos(lat1),
		math.Cos(ang)-math.Sin(lat1)*math.Sin(lat2))
	return lat2 * 180 / math.Pi, lng2 * 180 / math.Pi
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func durationEnv(k string, def time.Duration) time.Duration {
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

func envBool(k string, def bool) bool {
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

func intEnv(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}
