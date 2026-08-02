package worker

import (
	"context"
	"encoding/json"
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
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/pkg/geo"
)

const ConsumerETA = "dispatch-eta"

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
type ETAWorker struct {
	Pool *pgxpool.Pool
	Svc  dispatch.Service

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

	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerETA, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	if w.Svc == nil {
		return nil
	}
	lat, _ := asFloat(evt.Payload["lat"])
	lng, _ := asFloat(evt.Payload["lng"])
	speed, _ := asFloat(evt.Payload["speedKmh"])

	jobs, err := w.Svc.ActiveJobsByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	// Always mark recent so idle trucks also skip until the next interval.
	w.Recent.Set(key, struct{}{})
	if len(jobs) == 0 {
		return nil
	}

	// Prefer live ping speed; floor at 25 km/h (avoids AVG over positions history).
	avgSpeed := speed
	if avgSpeed < 25 {
		avgSpeed = 25
	}

	mode := autoArriveMode()
	for _, j := range jobs {
		var next *dispatch.Stop
		for i := range j.Stops {
			st := &j.Stops[i]
			if st.Status == dispatch.StopArrived {
				if st.WindowEnd != nil && time.Now().UTC().After(*st.WindowEnd) {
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
			dist := dispatchpg.HaversineKm(lat, lng, next.Lat, next.Lng)
			hours := dist / avgSpeed
			eta := time.Now().UTC().Add(time.Duration(hours * float64(time.Hour)))
			_ = w.Svc.UpdateStopETA(ctx, evt.TenantID, next.ID, eta)
		}
		if next.WindowEnd != nil && time.Now().UTC().After(*next.WindowEnd) {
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
