package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/dispatch"
	dispatchpg "github.com/ostoul/ostoul-api/internal/dispatch/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/pkg/geo"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerDetour = "dispatch-detour"

// AlertCreator creates alert rows.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// DetourStore backs corridor dwell + settings for route.deviated.
type DetourStore interface {
	GetSettings(ctx context.Context, tenantID string) (dispatch.TenantSettings, error)
	ActiveJobsByVehicle(ctx context.Context, tenantID, vehicleID string) ([]dispatch.Job, error)
	DetourOffSince(ctx context.Context, tenantID, jobID string) (time.Time, float64, bool, error)
	MarkDetourOff(ctx context.Context, tenantID, jobID, vehicleID string, distanceM float64, at time.Time) error
	ClearDetourOff(ctx context.Context, tenantID, jobID string) error
}

// DetourWorker emits route.deviated when a vehicle stays off the planned stop
// corridor for DetourMinMinutes. Tenant must opt in via detourAlertEnabled.
// Corridor = ordered stop lat/lng polyline (same proxy as school; no OSRM required).
type DetourWorker struct {
	Pool             *pgxpool.Pool
	Store            DetourStore
	Alerts           AlertCreator
	Bus              eventbus.Bus
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
}

func (w *DetourWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	if w.Store == nil {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	lat, okLat := asFloat(evt.Payload["lat"])
	lng, okLng := asFloat(evt.Payload["lng"])
	if !okLat || !okLng {
		return nil
	}

	settings, err := w.Store.GetSettings(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	if !settings.DetourAlertEnabled {
		return nil
	}
	corridor := settings.DetourCorridorRadiusM
	if corridor <= 0 {
		corridor = dispatch.DefaultDetourCorridorRadiusM
	}
	minMinutes := settings.DetourMinMinutes
	if minMinutes < 1 {
		minMinutes = dispatch.DefaultDetourMinMinutes
	}

	jobs, err := w.Store.ActiveJobsByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}

	at := evt.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}

	for _, j := range jobs {
		pts := plannedStopPolyline(j)
		if len(pts) < 2 {
			_ = w.Store.ClearDetourOff(ctx, evt.TenantID, j.ID)
			continue
		}
		dist := geo.DistanceToPolylineM(lat, lng, pts)
		if dist <= float64(corridor) {
			_ = w.Store.ClearDetourOff(ctx, evt.TenantID, j.ID)
			continue
		}
		if err := w.Store.MarkDetourOff(ctx, evt.TenantID, j.ID, vehicleID, dist, at); err != nil {
			return err
		}
		since, _, ok, err := w.Store.DetourOffSince(ctx, evt.TenantID, j.ID)
		if err != nil || !ok {
			return err
		}
		if at.Sub(since) < time.Duration(minMinutes)*time.Minute {
			continue
		}
		bucket := since.UTC().Truncate(time.Duration(minMinutes) * time.Minute).Format(time.RFC3339)
		claim := claimDetour(w.Pool, w.ClaimIdempotency)
		okClaim, err := claim(ctx, ConsumerDetour, "deviated:"+j.ID+":"+bucket)
		if err != nil || !okClaim {
			return err
		}
		if err := w.emit(ctx, evt.TenantID, j.ID, vehicleID, j.DriverID, dist, corridor, minMinutes, lat, lng); err != nil {
			return err
		}
	}
	return nil
}

func plannedStopPolyline(j dispatch.Job) []geo.Point {
	out := make([]geo.Point, 0, len(j.Stops))
	for _, st := range j.Stops {
		if st.Status == dispatch.StopSkipped || st.Status == dispatch.StopFailed {
			continue
		}
		if st.Lat == 0 && st.Lng == 0 {
			continue
		}
		out = append(out, geo.Point{Lat: st.Lat, Lng: st.Lng})
	}
	return out
}

func (w *DetourWorker) emit(
	ctx context.Context,
	tenantID, jobID, vehicleID, driverID string,
	distanceM float64, corridorM, minMinutes int,
	lat, lng float64,
) error {
	payload := map[string]any{
		"jobId": jobID, "vehicleId": vehicleID, "driverId": driverID,
		"reason": "corridor", "distanceM": distanceM,
		"corridorRadiusM": corridorM, "minMinutes": minMinutes,
		"lat": lat, "lng": lng,
	}
	if w.Alerts != nil {
		al, aerr := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  tenantID,
			Severity:  alerts.SeverityWarning,
			Type:      "route_deviation",
			VehicleID: vehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
			Notes:     fmt.Sprintf("Off planned job corridor for ≥%d min (job %s)", minMinutes, jobID),
		})
		if aerr == nil {
			payload["alertId"] = al.ID
			_ = publishDetour(ctx, w.Bus, eventbus.TypeAlertCreated, tenantID, al.ID+":route_deviated", map[string]any{
				"alertId": al.ID, "type": "route_deviation", "vehicleId": vehicleID, "jobId": jobID,
			})
		}
	}
	dedupe := fmt.Sprintf("route.deviated:%s:%s", jobID, time.Now().UTC().Format(time.RFC3339Nano))
	return publishDetour(ctx, w.Bus, eventbus.TypeRouteDeviated, tenantID, dedupe, payload)
}

func claimDetour(pool *pgxpool.Pool, override func(context.Context, string, string) (bool, error)) func(context.Context, string, string) (bool, error) {
	if override != nil {
		return override
	}
	return func(ctx context.Context, consumer, key string) (bool, error) {
		if pool == nil {
			return true, nil
		}
		return outbox.ClaimIdempotency(ctx, pool, consumer, key)
	}
}

func publishDetour(ctx context.Context, bus eventbus.Bus, typ eventbus.Type, tenantID, idem string, payload map[string]any) error {
	if bus == nil {
		return nil
	}
	return bus.Publish(ctx, eventbus.Envelope{
		ID:             ids.New("evt"),
		Type:           typ,
		OccurredAt:     time.Now().UTC(),
		Producer:       ConsumerDetour,
		TenantID:       tenantID,
		IdempotencyKey: idem,
		Payload:        payload,
	})
}

// Ensure *dispatchpg.Service satisfies DetourStore at compile time.
var _ DetourStore = (*dispatchpg.Service)(nil)
