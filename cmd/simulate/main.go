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
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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
	secret := cfg.Traccar.WebhookSecret
	if secret == "" {
		secret = getenv("OSTOUL_TRACCAR_WEBHOOK_SECRET", "dev-webhook-secret")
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
		if n, err := syncMappings(ctx, pool, cfg, devices); err != nil {
			log.Warn("traccar sync", "err", err)
		} else if n > 0 {
			log.Info("synced traccar device ids", "count", n)
			devices, _ = loadDevices(ctx, pool)
		}
	}

	client := &http.Client{Timeout: 10 * time.Second}
	log.Info("device simulator started",
		"devices", len(devices),
		"interval", interval.String(),
		"mode", mode,
		"osmand", osmandURL,
		"webhook", webhookURL,
	)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Immediate first tick.
	tick(ctx, log, client, devices, interval, mode, osmandURL, webhookURL, secret)
	for {
		select {
		case <-ctx.Done():
			log.Info("simulator stopped")
			return
		case <-ticker.C:
			tick(ctx, log, client, devices, interval, mode, osmandURL, webhookURL, secret)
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
) {
	now := time.Now().UTC()
	okOsm, okWH, fail := 0, 0, 0
	for _, d := range devices {
		advance(d, interval, now)
		if mode == "osmand" || mode == "both" {
			if err := sendOsmAnd(ctx, client, osmandURL, d, now); err != nil {
				log.Debug("osmand", "imei", d.IMEI, "err", err)
				fail++
			} else {
				okOsm++
			}
		}
		if mode == "webhook" || mode == "both" {
			if err := sendWebhook(ctx, client, webhookURL, secret, d, now); err != nil {
				log.Debug("webhook", "device", d.OstoulDeviceID, "err", err)
				fail++
			} else {
				okWH++
			}
		}
	}
	log.Info("tick", "osmand_ok", okOsm, "webhook_ok", okWH, "failures", fail, "at", now.Format(time.RFC3339))
}

func loadDevices(ctx context.Context, pool *pgxpool.Pool) ([]*simDevice, error) {
	rows, err := pool.Query(ctx, `
		SELECT d.id, COALESCE(d.vehicle_id, ''), COALESCE(v.plate, ''),
		       d.imei, d.serial, m.traccar_device_id,
		       COALESCE(p.lat, 33.57), COALESCE(p.lng, -7.59),
		       COALESCE(p.speed_kmh, 0), COALESCE(p.heading, 90), COALESCE(p.altitude_m, 40),
		       COALESCE(p.ignition, false),
		       COALESCE((p.attributes->>'fuel')::float8, 50),
		       COALESCE((p.attributes->>'odometer')::float8, 50000)
		FROM devices d
		JOIN device_mappings m ON m.ostoul_device_id = d.id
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
		if err := rows.Scan(
			&d.OstoulDeviceID, &d.VehicleID, &d.Plate,
			&d.IMEI, &d.Serial, &d.TraccarDeviceID,
			&d.Lat, &d.Lng, &d.SpeedKmh, &d.Heading, &d.AltitudeM,
			&d.Ignition, &d.FuelPct, &d.OdometerKm,
		); err != nil {
			return nil, err
		}
		d.Profile = seedSimProfile(d.VehicleID, d.OstoulDeviceID)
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

// seedSimProfile matches cmd/seed vehicle behaviors. Live vehicles.status is
// telemetry-derived and must not drive the simulator (feedback loop).
func seedSimProfile(vehicleID, deviceID string) string {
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
	// device id seed_dev_N → same index as seed_veh_N
	if strings.HasPrefix(deviceID, "seed_dev_") {
		n := strings.TrimPrefix(deviceID, "seed_dev_")
		if p, ok := profiles["seed_veh_"+n]; ok {
			return p
		}
	}
	return "moving"
}

func syncMappings(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, devices []*simDevice) (int, error) {
	client := traccar.NewHTTPDeviceClient(cfg.Traccar.BaseURL, cfg.Traccar.APIToken)
	n := 0
	for _, d := range devices {
		uniqueID := d.IMEI
		if uniqueID == "" {
			uniqueID = d.Serial
		}
		id, err := client.EnsureDevice(ctx, uniqueID, d.Serial)
		if err != nil {
			return n, fmt.Errorf("%s: %w", d.OstoulDeviceID, err)
		}
		if _, err := pool.Exec(ctx, `
			UPDATE device_mappings SET traccar_device_id=$2
			WHERE ostoul_device_id=$1`, d.OstoulDeviceID, id); err != nil {
			return n, err
		}
		d.TraccarDeviceID = id
		n++
	}
	return n, nil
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
