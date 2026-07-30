// Command simulate emits realistic device telemetry for seeded fleet vehicles.
// Default mode is OsmAnd → Traccar (same path as OBD trackers). Optional modes
// post PositionData straight to the Ostoul webhook, or both.
package main

import (
	"context"
	"encoding/json"
	"fmt"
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
	OstoulDeviceID  string
	VehicleID       string
	Plate           string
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
	webhookURL := getenv("OSTOUL_SIM_WEBHOOK_URL", "http://localhost:8080/internal/traccar/webhook")
	mode := strings.ToLower(getenv("OSTOUL_SIM_MODE", "osmand")) // osmand|webhook|both
	heavy := envBool("OSTOUL_SIM_HEAVY", false)
	workers := intEnv("OSTOUL_SIM_WORKERS", 64)
	secret := cfg.Traccar.WebhookSecret
	if secret == "" {
		secret = getenv("OSTOUL_TRACCAR_WEBHOOK_SECRET", "dev-webhook-secret")
	}
	if heavy {
		// Pilot envelope: all seeded devices fire every 5s.
		interval = 5 * time.Second
		if workers < 16 {
			workers = 16
		}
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
		log.Error("no seed devices found — run make seed first")
		os.Exit(1)
	}

	if cfg.Traccar.APIToken != "" {
		if n, err := syncMappings(ctx, pool, cfg); err != nil {
			log.Warn("traccar sync", "err", err)
		} else if n > 0 {
			log.Info("synced traccar device ids", "count", n)
			devices, _ = loadDevices(ctx, pool)
		}
	}

	transport := &http.Transport{
		MaxIdleConns:        256,
		MaxIdleConnsPerHost: 128,
		MaxConnsPerHost:     128,
		IdleConnTimeout:     90 * time.Second,
	}
	client := &http.Client{Timeout: 15 * time.Second, Transport: transport}
	log.Info("device simulator started",
		"devices", len(devices),
		"interval", interval.String(),
		"mode", mode,
		"heavy", heavy,
		"workers", workers,
		"osmand", osmandURL,
		"webhook", webhookURL,
	)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Immediate first tick.
	tick(ctx, log, client, devices, interval, mode, osmandURL, webhookURL, secret, heavy, workers)
	for {
		select {
		case <-ctx.Done():
			log.Info("simulator stopped")
			return
		case <-ticker.C:
			tick(ctx, log, client, devices, interval, mode, osmandURL, webhookURL, secret, heavy, workers)
		}
	}
}

func tick(
	ctx context.Context,
	log *slog.Logger,
	client *http.Client,
	devices []*simDevice,
	interval time.Duration,
	mode, osmandURL, webhookURL, secret string,
	heavy bool,
	workers int,
) {
	now := time.Now().UTC()
	started := time.Now()
	// Advance all devices before IO so motion stays deterministic under concurrency.
	for _, d := range devices {
		advance(d, interval, now)
	}

	var okOsm, okWH, fail atomic.Int64
	sendOne := func(d *simDevice) {
		if mode == "osmand" || mode == "both" {
			if err := sendOsmAnd(ctx, client, osmandURL, d, now); err != nil {
				log.Debug("osmand", "imei", d.IMEI, "err", err)
				fail.Add(1)
			} else {
				okOsm.Add(1)
			}
		}
		if mode == "webhook" || mode == "both" {
			if err := sendWebhook(ctx, client, webhookURL, secret, d, now); err != nil {
				log.Debug("webhook", "device", d.OstoulDeviceID, "err", err)
				fail.Add(1)
			} else {
				okWH.Add(1)
			}
		}
	}

	if !heavy || workers <= 1 || len(devices) <= 8 {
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
		"webhook_ok", okWH.Load(),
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
	rows, err := pool.Query(ctx, `
		SELECT d.id, COALESCE(d.vehicle_id, ''), COALESCE(v.plate, ''),
		       COALESCE(v.status, 'moving'),
		       d.imei, d.serial, COALESCE(m.traccar_device_id, ''),
		       COALESCE(p.lat, 33.57), COALESCE(p.lng, -7.59),
		       COALESCE(p.speed_kmh, 0), COALESCE(p.heading, 90), COALESCE(p.altitude_m, 40),
		       COALESCE(p.ignition, false),
		       COALESCE((p.attributes->>'fuel')::float8, 50),
		       COALESCE((p.attributes->>'odometer')::float8, 50000)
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
		WHERE d.id LIKE 'seed_%'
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
		if err := rows.Scan(
			&d.OstoulDeviceID, &d.VehicleID, &d.Plate, &status,
			&d.IMEI, &d.Serial, &d.TraccarDeviceID,
			&d.Lat, &d.Lng, &d.SpeedKmh, &d.Heading, &d.AltitudeM,
			&d.Ignition, &d.FuelPct, &d.OdometerKm,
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
		i++
		out = append(out, &d)
	}
	return out, rows.Err()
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
		WHERE d.id LIKE 'seed_%' ORDER BY d.id`)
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

func advance(d *simDevice, dt time.Duration, now time.Time) {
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
		d.Lat += (rand.Float64() - 0.5) * 0.00002
		d.Lng += (rand.Float64() - 0.5) * 0.00002
		d.BatteryPct = math.Max(5, d.BatteryPct-0.002)
		d.Sat = 3 + rand.Intn(3)
	case "parked", "maintenance":
		d.SpeedKmh = 0
		d.Ignition = status == "maintenance"
		d.Lat += (rand.Float64() - 0.5) * 0.00001
		d.Lng += (rand.Float64() - 0.5) * 0.00001
		d.BatteryPct = math.Min(100, d.BatteryPct+0.01) // plugged / resting
		d.Sat = 6 + rand.Intn(4)
	case "idling":
		d.SpeedKmh = rand.Float64() * 1.5
		d.Ignition = true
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
		d.Heading = math.Mod(d.Heading+(rand.Float64()-0.5)*18+360, 360)
		distKm := d.SpeedKmh * hours
		d.Lat, d.Lng = destination(d.Lat, d.Lng, d.Heading, distKm)
		d.OdometerKm += distKm
		d.AltitudeM = clamp(d.AltitudeM+(rand.Float64()-0.5)*3, 5, 250)
		d.BatteryPct = math.Max(15, d.BatteryPct-0.02)
		d.FuelPct = math.Max(5, d.FuelPct-distKm*0.08)
		d.Sat = 9 + rand.Intn(5)
	}

	_ = now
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
	if d.Ignition {
		q.Set("ignition", "true")
	} else {
		q.Set("ignition", "false")
	}
	q.Set("charge", fmt.Sprintf("%t", d.SpeedKmh < 1 && d.BatteryPct > 80))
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
	if res.StatusCode >= 300 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func sendWebhook(ctx context.Context, client *http.Client, webhookURL, secret string, d *simDevice, now time.Time) error {
	if d.TraccarDeviceID == "" {
		return fmt.Errorf("no traccar mapping for %s — run EnsureMapping / set OSTOUL_TRACCAR_API_TOKEN", d.OstoulDeviceID)
	}
	traccarID, err := strconv.ParseInt(d.TraccarDeviceID, 10, 64)
	if err != nil {
		return fmt.Errorf("traccar id %q: %w", d.TraccarDeviceID, err)
	}
	attrs := map[string]any{
		"ignition":      d.Ignition,
		"battery":       d.BatteryPct,
		"batteryLevel":  d.BatteryPct,
		"sat":           d.Sat,
		"motion":        d.SpeedKmh > 3,
		"fuel":          math.Round(d.FuelPct*10) / 10,
		"odometer":      math.Round(d.OdometerKm),
		"totalDistance": math.Round(d.OdometerKm * 1000),
		"rssi":          2 + rand.Intn(4),
		"charge":        d.SpeedKmh < 1 && d.BatteryPct > 80,
		"operator":      "Maroc Telecom",
		"protocol":      "osmand",
		"sim":           true,
		"plate":         d.Plate,
	}
	body := map[string]any{
		"position": map[string]any{
			"id":         d.PosSeq,
			"deviceId":   traccarID,
			"protocol":   "osmand",
			"serverTime": now.Format(time.RFC3339Nano),
			"deviceTime": now.Format(time.RFC3339Nano),
			"fixTime":    now.Format(time.RFC3339Nano),
			"valid":      true,
			"latitude":   d.Lat,
			"longitude":  d.Lng,
			"altitude":   d.AltitudeM,
			"speed":      d.SpeedKmh / 1.852, // knots
			"course":     d.Heading,
			"accuracy":   5.0,
			"attributes": attrs,
		},
		"device": map[string]any{
			"id":       traccarID,
			"name":     d.Serial,
			"uniqueId": d.IMEI,
			"status":   presenceStatus(d),
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("X-Ostoul-Webhook-Secret", secret)
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func presenceStatus(d *simDevice) string {
	if strings.EqualFold(d.Profile, "offline") {
		return "offline"
	}
	return "online"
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
