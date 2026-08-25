package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
	"github.com/ostoul/ostoul-api/internal/waste"
	"github.com/ostoul/ostoul-api/pkg/geo"
)

const ConsumerWasteProgress = "waste-progress"

// ProgressStore is the waste surface used by ProgressWorker.
type ProgressStore interface {
	TenantHasWaste(ctx context.Context, tenantID string) (bool, error)
	ListActiveRunStopsByVehicle(ctx context.Context, tenantID, vehicleID string) ([]waste.RunStop, error)
	MarkStopEntered(ctx context.Context, tenantID, runID, stopID string, at time.Time, vehicleID string, lat, lng *float64) error
	ClearStopEntered(ctx context.Context, tenantID, runID, stopID string) error
	ServiceStop(ctx context.Context, tenantID, runID, stopID string, in waste.ServiceStopInput) (waste.RunStop, error)
	ListRunsNeedingMissSweep(ctx context.Context, beforeDate string, limit int) ([]waste.Run, error)
	SweepRunMisses(ctx context.Context, tenantID, runID, reason string) (int, error)
}

// GeofenceLookup loads a geofence for radius/polygon contains checks.
type GeofenceLookup interface {
	Get(ctx context.Context, tenantID, id string) (geofences.Geofence, error)
}

// ProgressWorker auto-services stops after geofence/radius dwell and sweeps end-of-window misses.
type ProgressWorker struct {
	Pool             *pgxpool.Pool
	Svc              ProgressStore
	Geofences        GeofenceLookup
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
	DwellSec         int
	// Filter optionally caches waste entitlement + active stops (TSO S7.2).
	Filter *verticalfilter.Gate
}

func (w *ProgressWorker) dwellSec() int {
	if w.DwellSec > 0 {
		return w.DwellSec
	}
	return waste.DefaultDwellSec
}

func (w *ProgressWorker) claim(ctx context.Context, consumer, key string) (bool, error) {
	if w.ClaimIdempotency != nil {
		return w.ClaimIdempotency(ctx, consumer, key)
	}
	if w.Pool == nil {
		return true, nil
	}
	return outbox.ClaimIdempotency(ctx, w.Pool, consumer, key)
}

func (w *ProgressWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if w.Svc == nil || evt.TenantID == "" {
		return nil
	}
	switch evt.Type {
	case eventbus.TypeGeofenceEntered:
		return w.handleGeofenceEntered(ctx, evt)
	case eventbus.TypePositionReceived:
		return w.handlePosition(ctx, evt)
	default:
		return nil
	}
}

func (w *ProgressWorker) tenantHasWaste(ctx context.Context, tenantID string) (bool, error) {
	if w.Filter != nil {
		return w.Filter.TenantEntitled(ctx, tenantID, billing.EntitlementWaste)
	}
	return w.Svc.TenantHasWaste(ctx, tenantID)
}

func (w *ProgressWorker) handleGeofenceEntered(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := w.claim(ctx, ConsumerWasteProgress, evt.IdempotencyKey+":waste.enter")
	if err != nil || !ok {
		return err
	}
	entitled, err := w.tenantHasWaste(ctx, evt.TenantID)
	if err != nil || !entitled {
		return err
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	geofenceID, _ := evt.Payload["geofenceId"].(string)
	if vehicleID == "" || geofenceID == "" {
		return nil
	}
	at := evt.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	lat, lng := floatPtr(evt.Payload["lat"]), floatPtr(evt.Payload["lng"])
	stops, err := w.Svc.ListActiveRunStopsByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	for _, st := range stops {
		if st.GeofenceID == "" || st.GeofenceID != geofenceID {
			continue
		}
		if err := w.Svc.MarkStopEntered(ctx, evt.TenantID, st.RunID, st.StopID, at, vehicleID, lat, lng); err != nil {
			return err
		}
	}
	return nil
}

func (w *ProgressWorker) handlePosition(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	lat, okLat := asFloat(evt.Payload["lat"])
	lng, okLng := asFloat(evt.Payload["lng"])
	if !okLat || !okLng {
		return nil
	}
	entitled, err := w.tenantHasWaste(ctx, evt.TenantID)
	if err != nil || !entitled {
		return err
	}
	if w.Filter != nil {
		relevant, err := w.Filter.WasteStopsRelevant(ctx, evt.TenantID, vehicleID)
		if err != nil || !relevant {
			return err
		}
	}
	at := evt.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	stops, err := w.Svc.ListActiveRunStopsByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	dwell := time.Duration(w.dwellSec()) * time.Second
	for _, st := range stops {
		inside, err := w.insideStop(ctx, evt.TenantID, st, *lat, *lng)
		if err != nil {
			if w.Log != nil {
				w.Log.Warn("waste-progress inside", "stopId", st.StopID, "err", err)
			}
			continue
		}
		if !inside {
			if st.EnteredAt != nil {
				_ = w.Svc.ClearStopEntered(ctx, evt.TenantID, st.RunID, st.StopID)
			}
			continue
		}
		if st.EnteredAt == nil {
			if err := w.Svc.MarkStopEntered(ctx, evt.TenantID, st.RunID, st.StopID, at, vehicleID, lat, lng); err != nil {
				return err
			}
			continue
		}
		if at.Sub(st.EnteredAt.UTC()) < dwell {
			continue
		}
		ok, err := w.claim(ctx, ConsumerWasteProgress, "waste.dwell:"+st.RunID+":"+st.StopID)
		if err != nil || !ok {
			return err
		}
		_, err = w.Svc.ServiceStop(ctx, evt.TenantID, st.RunID, st.StopID, waste.ServiceStopInput{
			Method: waste.VerifyDwell,
			Lat:    lat,
			Lng:    lng,
		})
		if err != nil && w.Log != nil {
			w.Log.Warn("waste-progress dwell service", "runId", st.RunID, "stopId", st.StopID, "err", err)
		}
	}
	return nil
}

func (w *ProgressWorker) insideStop(ctx context.Context, tenantID string, st waste.RunStop, lat, lng float64) (bool, error) {
	if st.Lat != nil && st.Lng != nil {
		r := st.RadiusM
		if r <= 0 {
			r = 50
		}
		return geo.HaversineM(*st.Lat, *st.Lng, lat, lng) <= float64(r), nil
	}
	if st.GeofenceID == "" || w.Geofences == nil {
		return false, nil
	}
	g, err := w.Geofences.Get(ctx, tenantID, st.GeofenceID)
	if err != nil {
		return false, err
	}
	return geofences.Contains(g, lat, lng), nil
}

// Run polls end-of-window miss sweeps (runs whose run_date is before today UTC).
func (w *ProgressWorker) Run(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 60 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := w.tick(ctx); err != nil && w.Log != nil {
				w.Log.Warn("waste-progress sweep", "err", err)
			}
		}
	}
}

func (w *ProgressWorker) tick(ctx context.Context) error {
	if w.Svc == nil {
		return nil
	}
	today := time.Now().UTC().Format("2006-01-02")
	runs, err := w.Svc.ListRunsNeedingMissSweep(ctx, today, 100)
	if err != nil {
		return err
	}
	for _, run := range runs {
		ok, err := w.claim(ctx, ConsumerWasteProgress, "waste.sweep:"+run.ID)
		if err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		entitled, err := w.Svc.TenantHasWaste(ctx, run.TenantID)
		if err != nil || !entitled {
			continue
		}
		if _, err := w.Svc.SweepRunMisses(ctx, run.TenantID, run.ID, waste.MissReasonEndOfWindow); err != nil && w.Log != nil {
			w.Log.Warn("waste-progress miss sweep", "runId", run.ID, "err", err)
		}
	}
	return nil
}

// TickForTest runs one end-of-window sweep cycle.
func (w *ProgressWorker) TickForTest(ctx context.Context) error {
	return w.tick(ctx)
}

func asFloat(v any) (*float64, bool) {
	switch n := v.(type) {
	case float64:
		return &n, true
	case float32:
		f := float64(n)
		return &f, true
	case int:
		f := float64(n)
		return &f, true
	case int64:
		f := float64(n)
		return &f, true
	default:
		return nil, false
	}
}

func floatPtr(v any) *float64 {
	f, ok := asFloat(v)
	if !ok {
		return nil
	}
	return f
}
