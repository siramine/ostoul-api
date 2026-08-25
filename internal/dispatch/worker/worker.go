package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/observ"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/pkg/geo"
)

const ConsumerETA = "dispatch-eta"

const (
	etaSourceOSRM      = "osrm"
	etaSourceHaversine = "haversine"
)

func autoArriveMode() string {
	m := strings.ToLower(strings.TrimSpace(os.Getenv("OSTOUL_AUTO_ARRIVE")))
	switch m {
	case "auto", "off", "suggest":
		return m
	default:
		return "suggest"
	}
}

func etaMinInterval() time.Duration {
	sec := 20
	if v := strings.TrimSpace(os.Getenv("OSTOUL_ETA_MIN_INTERVAL_SEC")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 5 && n <= 300 {
			sec = n
		}
	}
	return time.Duration(sec) * time.Second
}

// ETAWorker updates stop ETAs from live positions and emits job.late / arrive suggest.
// Throttled per vehicle so rapid GPS pings do not hammer Postgres.
// When Routing is enabled, ETA uses OSRM road duration (free-flow); otherwise haversine ÷ speed.
type ETAWorker struct {
	Pool *pgxpool.Pool
	Svc  dispatch.Service
	// Routing is optional OSRM client. Nil / disabled = haversine only.
	Routing routing.Client
	// Metrics records eta_source / routing fallback counters (optional).
	Metrics *observ.Registry
	Log     *slog.Logger

	// Recent: vehicle recently ran an ETA pass (throttle).
	Recent *ttlcache.Cache[struct{}]
}

func (w *ETAWorker) ensureCaches() {
	if w.Recent == nil {
		w.Recent = ttlcache.New[struct{}](etaMinInterval())
	}
}

func (w *ETAWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	w.ensureCaches()
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	key := evt.TenantID + ":" + vehicleID
	if _, recent := w.Recent.Get(key); recent {
		return nil
	}
	if w.Svc == nil {
		return nil
	}

	// Scope filter before claim (TSO S4.1): idle vehicles with no active jobs
	// must not write processed_events every throttle window.
	jobs, err := w.Svc.ActiveJobsByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	// Always mark recent so idle trucks also skip until the next interval.
	w.Recent.Set(key, struct{}{})
	if len(jobs) == 0 {
		return nil
	}

	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerETA, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	lat, _ := asFloat(evt.Payload["lat"])
	lng, _ := asFloat(evt.Payload["lng"])
	speed, _ := asFloat(evt.Payload["speedKmh"])

	// Prefer live ping speed; floor at 25 km/h (avoids AVG over positions history).
	avgSpeed := speed
	if avgSpeed < 25 {
		avgSpeed = 25
	}

	mode := autoArriveMode()
	now := time.Now().UTC()
	for _, j := range jobs {
		var next *dispatch.Stop
		for i := range j.Stops {
			st := &j.Stops[i]
			if st.Status == dispatch.StopArrived {
				if st.WindowEnd != nil && now.After(*st.WindowEnd) {
					_ = w.Svc.MarkStopLate(ctx, evt.TenantID, j.ID, st.ID)
				}
				continue
			}
			if st.Status == dispatch.StopPending || st.Status == dispatch.StopEnRoute {
				next = st
				break
			}
		}
		if next == nil {
			continue
		}
		if next.Lat != 0 || next.Lng != 0 {
			eta, _ := w.computeStopETA(ctx, lat, lng, avgSpeed, next.Lat, next.Lng, now)
			_ = w.Svc.UpdateStopETA(ctx, evt.TenantID, next.ID, eta)
		}
		if next.WindowEnd != nil && now.After(*next.WindowEnd) {
			_ = w.Svc.MarkStopLate(ctx, evt.TenantID, j.ID, next.ID)
		}
		if mode == "off" {
			continue
		}
		near := w.nearStop(ctx, evt.TenantID, next, lat, lng)
		if !near {
			continue
		}
		if mode == "auto" {
			_, _ = w.Svc.ArriveStop(ctx, evt.TenantID, j.ID, next.ID, "eta-worker")
		} else {
			_ = w.Svc.SuggestArrive(ctx, evt.TenantID, j.ID, next.ID)
		}
	}
	return nil
}

// computeStopETA returns arrival time and source (osrm | haversine).
// OSRM failures (disabled, timeout, 5xx, NoRoute) never error out — always haversine fallback.
func (w *ETAWorker) computeStopETA(ctx context.Context, lat, lng, speedKmh, stopLat, stopLng float64, now time.Time) (time.Time, string) {
	if routing.Enabled(w.Routing) {
		res, err := w.Routing.Route(ctx, "", []routing.LatLng{
			{Lat: lat, Lng: lng},
			{Lat: stopLat, Lng: stopLng},
		}, routing.RouteOpts{Overview: "false"})
		if err == nil && res != nil {
			w.recordETASource(etaSourceOSRM, "")
			return now.Add(time.Duration(res.DurationS * float64(time.Second))), etaSourceOSRM
		}
		reason := fallbackReason(err)
		w.recordETASource(etaSourceHaversine, reason)
		if w.Log != nil {
			w.Log.Debug("eta routing fallback", "reason", reason, "err", err)
		}
	} else {
		w.recordETASource(etaSourceHaversine, "disabled")
	}
	return haversineETA(lat, lng, stopLat, stopLng, speedKmh, now), etaSourceHaversine
}

func haversineETA(lat, lng, stopLat, stopLng, speedKmh float64, now time.Time) time.Time {
	if speedKmh < 25 {
		speedKmh = 25
	}
	dist := dispatchpg.HaversineKm(lat, lng, stopLat, stopLng)
	hours := dist / speedKmh
	return now.Add(time.Duration(hours * float64(time.Hour)))
}

func fallbackReason(err error) string {
	if err == nil {
		return "error"
	}
	if errors.Is(err, routing.ErrDisabled) {
		return "disabled"
	}
	if errors.Is(err, routing.ErrNoRoute) {
		return "no_route"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
		return "timeout"
	case strings.Contains(msg, "status 5"):
		return "http_5xx"
	default:
		return "error"
	}
}

func (w *ETAWorker) recordETASource(source, fallbackReason string) {
	if w.Metrics == nil {
		return
	}
	w.Metrics.Inc("ostoul_eta_source_total", map[string]string{"source": source})
	if source == etaSourceHaversine && fallbackReason != "" {
		w.Metrics.Inc("ostoul_routing_fallback_total", map[string]string{"reason": fallbackReason})
	}
}

func (w *ETAWorker) nearStop(ctx context.Context, tenantID string, next *dispatch.Stop, lat, lng float64) bool {
	if next.GeofenceID != "" {
		var shape string
		var centerLat, centerLng, radiusM *float64
		var ringRaw []byte
		err := w.Pool.QueryRow(ctx, `
			SELECT shape, center_lat, center_lng, radius_m, ring
			FROM geofences WHERE id=$1 AND tenant_id=$2`, next.GeofenceID, tenantID).
			Scan(&shape, &centerLat, &centerLng, &radiusM, &ringRaw)
		if err == nil {
			g := geofences.Geofence{
				Shape:     geofences.Shape(shape),
				CenterLat: centerLat,
				CenterLng: centerLng,
				RadiusM:   radiusM,
			}
			var ring []geofences.Point
			if len(ringRaw) > 0 {
				_ = json.Unmarshal(ringRaw, &ring)
			}
			g.Ring = ring
			if geofences.Contains(g, lat, lng) {
				return true
			}
		}
	}
	if next.Lat != 0 || next.Lng != 0 {
		return geo.HaversineM(lat, lng, next.Lat, next.Lng) <= 150
	}
	return false
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
