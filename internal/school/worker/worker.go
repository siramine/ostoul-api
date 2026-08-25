package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
	"github.com/ostoul/ostoul-api/internal/routing"
	"github.com/ostoul/ostoul-api/internal/school"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const (
	ConsumerSchoolBoarding  = "school-boarding"
	ConsumerSchoolDeviation = "school-deviation"
	ConsumerSchoolArrival   = "school-arrival"
)

// AlertCreator creates alert rows.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// PushHook is an optional fan-out for mobile push (no-op provider OK).
type PushHook interface {
	NotifyMissedPickup(ctx context.Context, tenantID, runID, studentID, stopID, vehicleID, driverID string) error
	NotifyArrivalImminent(ctx context.Context, tenantID, runID, studentID string, etaAt time.Time, distanceM float64) error
	NotifyRouteDeviated(ctx context.Context, tenantID, runID, vehicleID, driverID string, notifyParent bool) error
}

// BoardingStore backs missed-pickup evaluation on stop depart.
type BoardingStore interface {
	GetRun(ctx context.Context, tenantID, runID string) (school.Run, error)
	ListStopPassengers(ctx context.Context, tenantID, stopID string) ([]string, error)
	StudentBoardedOrExcused(ctx context.Context, tenantID, runID, studentID string) (bool, error)
	MarkNoShow(ctx context.Context, tenantID, runID, studentID, stopID string) error
}

// PickupTarget is a student still waiting at a stop for arrival_imminent.
type PickupTarget = school.PickupTarget

// SafetyStore backs deviation + arrival workers.
type SafetyStore interface {
	GetSettings(ctx context.Context, tenantID string) (school.TenantSettings, error)
	FindInProgressRunByVehicle(ctx context.Context, tenantID, vehicleID string) (school.Run, bool, error)
	ListRunRoutePoints(ctx context.Context, tenantID, runID string) ([]school.Point, error)
	ListRunStops(ctx context.Context, tenantID, runID string) ([]school.RunStop, error)
	ListPendingPickupTargets(ctx context.Context, tenantID, runID string) ([]school.PickupTarget, error)
	ListGuardiansPreferringArrival(ctx context.Context, tenantID, studentID string) ([]string, error)
}

func claimFn(pool *pgxpool.Pool, override func(context.Context, string, string) (bool, error)) func(context.Context, string, string) (bool, error) {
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

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func publishCtx(ctx context.Context, bus eventbus.Bus, producer string, typ eventbus.Type, tenantID, idem string, payload map[string]any) error {
	if bus == nil {
		return nil
	}
	return bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: producer, Payload: payload,
	})
}

// BoardingWorker emits school.missed_pickup when a stop departs with expected students not boarded.
type BoardingWorker struct {
	Pool             *pgxpool.Pool
	Store            BoardingStore
	Alerts           AlertCreator
	Bus              eventbus.Bus
	Push             PushHook
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
}

func (w *BoardingWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypeSchoolStopDeparted {
		return nil
	}
	claim := claimFn(w.Pool, w.ClaimIdempotency)
	ok, err := claim(ctx, ConsumerSchoolBoarding, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	runID, _ := evt.Payload["runId"].(string)
	stopID, _ := evt.Payload["stopId"].(string)
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if runID == "" || stopID == "" || w.Store == nil {
		return nil
	}
	run, err := w.Store.GetRun(ctx, evt.TenantID, runID)
	if err != nil {
		return err
	}
	passengers, err := w.Store.ListStopPassengers(ctx, evt.TenantID, stopID)
	if err != nil {
		return err
	}
	for _, studentID := range passengers {
		okBoarded, err := w.Store.StudentBoardedOrExcused(ctx, evt.TenantID, runID, studentID)
		if err != nil {
			return err
		}
		if okBoarded {
			continue
		}
		dedupe := fmt.Sprintf("school.missed_pickup:%s:%s:%s", runID, stopID, studentID)
		ok, err := claim(ctx, ConsumerSchoolBoarding, dedupe)
		if err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		_ = w.Store.MarkNoShow(ctx, evt.TenantID, runID, studentID, stopID)
		payload := map[string]any{
			"runId": runID, "stopId": stopID, "studentId": studentID, "vehicleId": vehicleID,
			"driverId": run.DriverID,
		}
		if w.Alerts != nil {
			al, aerr := w.Alerts.Create(ctx, alerts.Alert{
				TenantID:  evt.TenantID,
				Severity:  alerts.SeverityWarning,
				Type:      "school_missed_pickup",
				VehicleID: vehicleID,
				Status:    alerts.StatusActive,
				CreatedAt: time.Now().UTC(),
				Notes:     fmt.Sprintf("Missed pickup student %s at stop %s", studentID, stopID),
			})
			if aerr == nil {
				payload["alertId"] = al.ID
				_ = publishCtx(ctx, w.Bus, ConsumerSchoolBoarding, eventbus.TypeAlertCreated, evt.TenantID, al.ID+":missed", map[string]any{
					"alertId": al.ID, "type": "school_missed_pickup", "vehicleId": vehicleID,
					"runId": runID, "studentId": studentID, "stopId": stopID,
				})
			}
		}
		if err := publishCtx(ctx, w.Bus, ConsumerSchoolBoarding, eventbus.TypeSchoolMissedPickup, evt.TenantID, dedupe, payload); err != nil {
			return err
		}
		if w.Push != nil {
			_ = w.Push.NotifyMissedPickup(ctx, evt.TenantID, runID, studentID, stopID, vehicleID, run.DriverID)
		}
	}
	return nil
}

// DeviationWorker detects corridor exits and skip-stop on school runs.
type DeviationWorker struct {
	Pool             *pgxpool.Pool
	Store            SafetyStore
	Alerts           AlertCreator
	Bus              eventbus.Bus
	Push             PushHook
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
	// Filter optionally skips vehicles without an in-progress school run (TSO S7.2).
	Filter *verticalfilter.Gate
}

func (w *DeviationWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeSchoolStopArrived:
		return w.handleSkipStop(ctx, evt)
	case eventbus.TypePositionReceived:
		return w.handleCorridor(ctx, evt)
	default:
		return nil
	}
}

func (w *DeviationWorker) handleSkipStop(ctx context.Context, evt eventbus.Envelope) error {
	runID, _ := evt.Payload["runId"].(string)
	stopID, _ := evt.Payload["stopId"].(string)
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if runID == "" || stopID == "" || w.Store == nil {
		return nil
	}
	stops, err := w.Store.ListRunStops(ctx, evt.TenantID, runID)
	if err != nil {
		return err
	}
	var arrivedSeq int = -1
	for _, s := range stops {
		if s.StopID == stopID {
			arrivedSeq = s.Seq
			break
		}
	}
	if arrivedSeq < 0 {
		return nil
	}
	skipped := false
	for _, s := range stops {
		if s.Seq < arrivedSeq && s.Status == school.StopPending {
			skipped = true
			break
		}
	}
	if !skipped {
		return nil
	}
	claim := claimFn(w.Pool, w.ClaimIdempotency)
	ok, err := claim(ctx, ConsumerSchoolDeviation, evt.IdempotencyKey+":skip")
	if err != nil || !ok {
		return err
	}
	settings, _ := w.Store.GetSettings(ctx, evt.TenantID)
	return w.emitDeviation(ctx, evt.TenantID, runID, vehicleID, "", "skip_stop",
		fmt.Sprintf("school.route_deviated:skip:%s:%s", runID, stopID),
		map[string]any{"reason": "skip_stop", "stopId": stopID}, settings.NotifyParentOnDeviation)
}

func (w *DeviationWorker) handleCorridor(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" || w.Store == nil {
		return nil
	}
	lat, okLat := asFloat(evt.Payload["lat"])
	lng, okLng := asFloat(evt.Payload["lng"])
	if !okLat || !okLng {
		return nil
	}
	if w.Filter != nil {
		ok, err := w.Filter.SchoolRunRelevant(ctx, evt.TenantID, vehicleID)
		if err != nil || !ok {
			return err
		}
	}
	run, found, err := w.Store.FindInProgressRunByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil || !found {
		return err
	}
	settings, err := w.Store.GetSettings(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	corridor := settings.CorridorRadiusM
	if corridor <= 0 {
		corridor = school.DefaultCorridorRadiusM
	}
	pts, err := w.Store.ListRunRoutePoints(ctx, evt.TenantID, run.ID)
	if err != nil || len(pts) == 0 {
		return err
	}
	dist := school.DistanceToPolylineM(lat, lng, pts)
	if dist <= float64(corridor) {
		return nil
	}
	at := evt.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	bucket := at.Truncate(10 * time.Minute).Format(time.RFC3339)
	claim := claimFn(w.Pool, w.ClaimIdempotency)
	ok, err := claim(ctx, ConsumerSchoolDeviation, "corridor:"+run.ID+":"+bucket)
	if err != nil || !ok {
		return err
	}
	return w.emitDeviation(ctx, evt.TenantID, run.ID, vehicleID, run.DriverID, "corridor",
		fmt.Sprintf("school.route_deviated:corridor:%s:%s", run.ID, bucket),
		map[string]any{"reason": "corridor", "distanceM": dist, "corridorRadiusM": corridor, "lat": lat, "lng": lng},
		settings.NotifyParentOnDeviation)
}

func (w *DeviationWorker) emitDeviation(
	ctx context.Context,
	tenantID, runID, vehicleID, driverID, reason, dedupe string,
	detail map[string]any,
	notifyParent bool,
) error {
	payload := map[string]any{
		"runId": runID, "vehicleId": vehicleID, "driverId": driverID, "reason": reason,
	}
	for k, v := range detail {
		payload[k] = v
	}
	if w.Alerts != nil {
		al, aerr := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  tenantID,
			Severity:  alerts.SeverityWarning,
			Type:      "school_route_deviation",
			VehicleID: vehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
			Notes:     fmt.Sprintf("Route deviation (%s) on run %s", reason, runID),
		})
		if aerr == nil {
			payload["alertId"] = al.ID
			_ = publishCtx(ctx, w.Bus, ConsumerSchoolDeviation, eventbus.TypeAlertCreated, tenantID, al.ID+":deviation", map[string]any{
				"alertId": al.ID, "type": "school_route_deviation", "vehicleId": vehicleID, "runId": runID,
			})
		}
	}
	if err := publishCtx(ctx, w.Bus, ConsumerSchoolDeviation, eventbus.TypeSchoolRouteDeviated, tenantID, dedupe, payload); err != nil {
		return err
	}
	if w.Push != nil {
		_ = w.Push.NotifyRouteDeviated(ctx, tenantID, runID, vehicleID, driverID, notifyParent)
	}
	return nil
}

// ArrivalWorker emits school.arrival_imminent when the bus nears a waiting student's stop.
type ArrivalWorker struct {
	Pool             *pgxpool.Pool
	Store            SafetyStore
	Bus              eventbus.Bus
	Push             PushHook
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
	// Routing is optional OSRM client; nil / down → haversine distance + speed ETA.
	Routing routing.Client
	// Filter optionally skips vehicles without an in-progress school run (TSO S7.2).
	Filter *verticalfilter.Gate
}

func (w *ArrivalWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" || w.Store == nil {
		return nil
	}
	lat, okLat := asFloat(evt.Payload["lat"])
	lng, okLng := asFloat(evt.Payload["lng"])
	if !okLat || !okLng {
		return nil
	}
	if w.Filter != nil {
		ok, err := w.Filter.SchoolRunRelevant(ctx, evt.TenantID, vehicleID)
		if err != nil || !ok {
			return err
		}
	}
	run, found, err := w.Store.FindInProgressRunByVehicle(ctx, evt.TenantID, vehicleID)
	if err != nil || !found {
		return err
	}
	settings, err := w.Store.GetSettings(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	threshold := settings.ArrivalImminentM
	if threshold <= 0 {
		threshold = school.DefaultArrivalImminentM
	}
	targets, err := w.Store.ListPendingPickupTargets(ctx, evt.TenantID, run.ID)
	if err != nil {
		return err
	}
	speed, _ := asFloat(evt.Payload["speedKmh"])
	claim := claimFn(w.Pool, w.ClaimIdempotency)
	now := time.Now().UTC()
	for _, t := range targets {
		dist, etaAt, _ := school.EstimateApproach(ctx, w.Routing, lat, lng, t.Lat, t.Lng, speed, now)
		if dist > float64(threshold) {
			continue
		}
		guardians, _ := w.Store.ListGuardiansPreferringArrival(ctx, evt.TenantID, t.StudentID)
		if len(guardians) == 0 {
			continue
		}
		dedupe := fmt.Sprintf("school.arrival_imminent:%s:%s", run.ID, t.StudentID)
		ok, err := claim(ctx, ConsumerSchoolArrival, dedupe)
		if err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		payload := map[string]any{
			"runId": run.ID, "studentId": t.StudentID, "stopId": t.StopID,
			"vehicleId": vehicleID, "etaAt": etaAt.Format(time.RFC3339), "distanceM": dist,
			"guardianIds": guardians,
		}
		if err := publishCtx(ctx, w.Bus, ConsumerSchoolArrival, eventbus.TypeSchoolArrivalImminent, evt.TenantID, dedupe, payload); err != nil {
			return err
		}
		if w.Push != nil {
			_ = w.Push.NotifyArrivalImminent(ctx, evt.TenantID, run.ID, t.StudentID, etaAt, dist)
		}
	}
	return nil
}
