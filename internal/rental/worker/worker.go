package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/geofences"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const (
	ConsumerRentalLimits  = "rental-limits"
	ConsumerRentalOverdue = "rental-overdue"
)

// LimitsRental is the rental surface used by LimitsWorker.
type LimitsRental interface {
	FindActiveByVehicle(ctx context.Context, tenantID, vehicleID string, asOf time.Time) (rental.Agreement, bool, error)
	GetRatePlan(ctx context.Context, tenantID, id string) (rental.RatePlan, error)
	TripDistanceSinceCheckout(ctx context.Context, tenantID, agreementID string) (float64, error)
	RecordBreach(ctx context.Context, tenantID string, in rental.RecordBreachInput) (rental.LimitBreach, bool, error)
}

// OverdueRental is the rental surface used by OverdueWorker.
type OverdueRental interface {
	ListDueOverdue(ctx context.Context, limit int) ([]rental.OverdueAgreement, error)
	RecordBreach(ctx context.Context, tenantID string, in rental.RecordBreachInput) (rental.LimitBreach, bool, error)
}

// AlertCreator creates alert rows for breaches.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// GeofenceGetter loads geofences for region checks.
type GeofenceGetter interface {
	Get(ctx context.Context, tenantID, id string) (geofences.Geofence, error)
}

// Execer runs optional alert_id backfill SQL (nil-safe in tests).
type Execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// LimitsWorker evaluates mileage / geofence / region limits for active rentals.
type LimitsWorker struct {
	Pool   *pgxpool.Pool
	Rental LimitsRental
	Alerts AlertCreator
	Geo    GeofenceGetter
	Bus    eventbus.Bus
	Log    *slog.Logger
	// ClaimIdempotency overrides outbox.ClaimIdempotency when set (tests).
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
	// Filter optionally skips vehicles without an active rental (TSO S7.2).
	Filter *verticalfilter.Gate
}

func (w *LimitsWorker) claim(ctx context.Context, consumer, key string) (bool, error) {
	if w.ClaimIdempotency != nil {
		return w.ClaimIdempotency(ctx, consumer, key)
	}
	if w.Pool == nil {
		return true, nil
	}
	return outbox.ClaimIdempotency(ctx, w.Pool, consumer, key)
}

func (w *LimitsWorker) exec(ctx context.Context, sql string, args ...any) {
	var ex Execer
	if w.Pool != nil {
		ex = w.Pool
	}
	if ex == nil {
		return
	}
	_, _ = ex.Exec(ctx, sql, args...)
}

func (w *LimitsWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypeTripEnded:
		return w.handleTripEnded(ctx, evt)
	case eventbus.TypeGeofenceExited:
		return w.handleGeofenceExited(ctx, evt)
	case eventbus.TypePositionReceived:
		return w.handlePosition(ctx, evt)
	default:
		return nil
	}
}

func (w *LimitsWorker) handleTripEnded(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	a, found, err := w.Rental.FindActiveByVehicle(ctx, evt.TenantID, vehicleID, evt.OccurredAt)
	if err != nil || !found {
		return err
	}
	included := 0
	if a.RatePlanID != "" {
		if plan, err := w.Rental.GetRatePlan(ctx, evt.TenantID, a.RatePlanID); err == nil {
			included = plan.IncludedKmPerDay
		}
	}
	limit, hasLimit := rental.EffectiveMileageLimitKm(a, included, time.Now().UTC())
	if !hasLimit {
		return nil
	}
	used, err := w.Rental.TripDistanceSinceCheckout(ctx, evt.TenantID, a.ID)
	if err != nil {
		return err
	}
	if used <= limit {
		return nil
	}
	ok, err := w.claim(ctx, ConsumerRentalLimits, evt.IdempotencyKey+":mileage")
	if err != nil || !ok {
		return err
	}
	dedupe := fmt.Sprintf("rental.mileage:%s", a.ID)
	return w.emitBreach(ctx, evt.TenantID, a, rental.BreachMileage, eventbus.TypeRentalMileageExceeded,
		"rental_mileage_exceeded", alerts.SeverityWarning, dedupe, "", &used, &limit,
		map[string]any{"distanceKm": used, "limitKm": limit, "tripId": evt.Payload["tripId"]},
		map[string]any{
			"agreementId": a.ID, "vehicleId": a.VehicleID, "customerId": a.CustomerID,
			"distanceKm": used, "limitKm": limit,
		})
}

func (w *LimitsWorker) handleGeofenceExited(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	geofenceID, _ := evt.Payload["geofenceId"].(string)
	if vehicleID == "" || geofenceID == "" {
		return nil
	}
	a, found, err := w.Rental.FindActiveByVehicle(ctx, evt.TenantID, vehicleID, evt.OccurredAt)
	if err != nil || !found {
		return err
	}
	if len(a.GeofenceIDs) == 0 {
		return nil
	}
	allowed := false
	for _, id := range a.GeofenceIDs {
		if id == geofenceID {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil
	}
	ok, err := w.claim(ctx, ConsumerRentalLimits, evt.IdempotencyKey+":geofence")
	if err != nil || !ok {
		return err
	}
	dedupe := fmt.Sprintf("rental.geofence:%s:%s:%s", a.ID, geofenceID, evt.IdempotencyKey)
	detail := map[string]any{"geofenceId": geofenceID}
	if lat, ok := asFloat(evt.Payload["lat"]); ok {
		detail["lat"] = lat
	}
	if lng, ok := asFloat(evt.Payload["lng"]); ok {
		detail["lng"] = lng
	}
	return w.emitBreach(ctx, evt.TenantID, a, rental.BreachGeofence, eventbus.TypeRentalGeofenceViolated,
		"rental_geofence_limit", alerts.SeverityWarning, dedupe, geofenceID, nil, nil, detail,
		map[string]any{
			"agreementId": a.ID, "vehicleId": a.VehicleID, "customerId": a.CustomerID, "geofenceId": geofenceID,
		})
}

func (w *LimitsWorker) handlePosition(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	lat, okLat := asFloat(evt.Payload["lat"])
	lng, okLng := asFloat(evt.Payload["lng"])
	if !okLat || !okLng {
		return nil
	}
	if w.Filter != nil {
		ok, err := w.Filter.RentalActiveRelevant(ctx, evt.TenantID, vehicleID, evt.OccurredAt)
		if err != nil || !ok {
			return err
		}
	}
	a, found, err := w.Rental.FindActiveByVehicle(ctx, evt.TenantID, vehicleID, evt.OccurredAt)
	if err != nil || !found || len(a.GeofenceIDs) == 0 {
		return err
	}
	at := evt.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	bucket := at.Truncate(5 * time.Minute).Format(time.RFC3339)
	ok, err := w.claim(ctx, ConsumerRentalLimits, "pos:"+a.ID+":"+bucket)
	if err != nil || !ok {
		return err
	}
	insideAny := false
	for _, gid := range a.GeofenceIDs {
		if w.Geo == nil {
			continue
		}
		g, err := w.Geo.Get(ctx, evt.TenantID, gid)
		if err != nil {
			continue
		}
		if geofences.Contains(g, lat, lng) {
			insideAny = true
			break
		}
	}
	if insideAny {
		return nil
	}
	hourKey := at.Format("2006-01-02T15")
	dedupe := fmt.Sprintf("rental.region:%s:%s", a.ID, hourKey)
	return w.emitBreach(ctx, evt.TenantID, a, rental.BreachRegion, eventbus.TypeRentalRegionViolated,
		"rental_region_limit", alerts.SeverityWarning, dedupe, "", nil, nil,
		map[string]any{"lat": lat, "lng": lng, "geofenceIds": a.GeofenceIDs},
		map[string]any{
			"agreementId": a.ID, "vehicleId": a.VehicleID, "customerId": a.CustomerID,
			"lat": lat, "lng": lng,
		})
}

func (w *LimitsWorker) emitBreach(
	ctx context.Context,
	tenantID string,
	a rental.Agreement,
	kind string,
	evtType eventbus.Type,
	alertType string,
	sev alerts.Severity,
	dedupe, geofenceID string,
	distanceKm, limitKm *float64,
	detail, payload map[string]any,
) error {
	b, created, err := w.Rental.RecordBreach(ctx, tenantID, rental.RecordBreachInput{
		AgreementID: a.ID, Kind: kind, GeofenceID: geofenceID,
		DistanceKm: distanceKm, LimitKm: limitKm, Detail: detail, DedupeKey: dedupe,
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	if w.Alerts != nil {
		al, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  tenantID,
			Severity:  sev,
			Type:      alertType,
			VehicleID: a.VehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		w.exec(ctx, `UPDATE rental_limit_breaches SET alert_id=$1 WHERE id=$2 AND tenant_id=$3`,
			al.ID, b.ID, tenantID)
		payload["alertId"] = al.ID
		_ = w.publish(ctx, eventbus.TypeAlertCreated, tenantID, al.ID+":"+string(evtType), map[string]any{
			"alertId": al.ID, "type": alertType, "vehicleId": a.VehicleID,
			"agreementId": a.ID, "customerId": a.CustomerID,
		})
	}
	payload["breachId"] = b.ID
	return w.publish(ctx, evtType, tenantID, dedupe, payload)
}

func (w *LimitsWorker) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: ConsumerRentalLimits, Payload: payload,
	})
}

// OverdueWorker polls active agreements past end_at + grace.
type OverdueWorker struct {
	Pool   *pgxpool.Pool
	Rental OverdueRental
	Alerts AlertCreator
	Bus    eventbus.Bus
	Log    *slog.Logger
	// ClaimIdempotency overrides outbox.ClaimIdempotency when set (tests).
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
}

func (w *OverdueWorker) claim(ctx context.Context, consumer, key string) (bool, error) {
	if w.ClaimIdempotency != nil {
		return w.ClaimIdempotency(ctx, consumer, key)
	}
	if w.Pool == nil {
		return true, nil
	}
	return outbox.ClaimIdempotency(ctx, w.Pool, consumer, key)
}

func (w *OverdueWorker) exec(ctx context.Context, sql string, args ...any) {
	if w.Pool == nil {
		return
	}
	_, _ = w.Pool.Exec(ctx, sql, args...)
}

func (w *OverdueWorker) Run(ctx context.Context, every time.Duration) {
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
				w.Log.Warn("rental-overdue tick", "err", err)
			}
		}
	}
}

func (w *OverdueWorker) tick(ctx context.Context) error {
	items, err := w.Rental.ListDueOverdue(ctx, 200)
	if err != nil {
		return err
	}
	for _, o := range items {
		if err := w.processOne(ctx, o); err != nil {
			if w.Log != nil {
				w.Log.Warn("rental-overdue item", "agreementId", o.ID, "err", err)
			}
		}
	}
	return nil
}

// TickForTest runs one overdue poll cycle (unit tests).
func (w *OverdueWorker) TickForTest(ctx context.Context) error {
	return w.tick(ctx)
}

func (w *OverdueWorker) processOne(ctx context.Context, o rental.OverdueAgreement) error {
	endUnix := int64(0)
	if o.EndAt != nil {
		endUnix = o.EndAt.UTC().Unix()
	}
	dedupe := fmt.Sprintf("rental.overdue:%s:%d", o.ID, endUnix)
	ok, err := w.claim(ctx, ConsumerRentalOverdue, dedupe)
	if err != nil || !ok {
		return err
	}
	endAtStr := ""
	if o.EndAt != nil {
		endAtStr = o.EndAt.UTC().Format(time.RFC3339)
	}
	b, created, err := w.Rental.RecordBreach(ctx, o.TenantID, rental.RecordBreachInput{
		AgreementID: o.ID, Kind: rental.BreachOverdue, DedupeKey: dedupe,
		Detail:     map[string]any{"endAt": endAtStr, "graceEndsAt": o.GraceEndsAt.UTC().Format(time.RFC3339)},
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	payload := map[string]any{
		"agreementId": o.ID, "vehicleId": o.VehicleID, "customerId": o.CustomerID,
		"endAt": o.EndAt, "graceEndsAt": o.GraceEndsAt, "breachId": b.ID,
	}
	if w.Alerts != nil {
		al, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  o.TenantID,
			Severity:  alerts.SeverityWarning,
			Type:      "rental_overdue",
			VehicleID: o.VehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		w.exec(ctx, `UPDATE rental_limit_breaches SET alert_id=$1 WHERE id=$2 AND tenant_id=$3`,
			al.ID, b.ID, o.TenantID)
		payload["alertId"] = al.ID
		_ = w.publish(ctx, eventbus.TypeAlertCreated, o.TenantID, al.ID+":overdue", map[string]any{
			"alertId": al.ID, "type": "rental_overdue", "vehicleId": o.VehicleID,
			"agreementId": o.ID, "customerId": o.CustomerID,
		})
	}
	return w.publish(ctx, eventbus.TypeRentalOverdue, o.TenantID, dedupe, payload)
}

func (w *OverdueWorker) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: ConsumerRentalOverdue, Payload: payload,
	})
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
