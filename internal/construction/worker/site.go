package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/construction"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerConstructionSite = "construction-site"

// SiteService is the construction surface used by the site worker.
type SiteService interface {
	TenantHasConstruction(ctx context.Context, tenantID string) (bool, error)
	FindActiveAssignment(ctx context.Context, tenantID, vehicleID string, at time.Time) (construction.ActiveAssignment, bool, error)
	RecordMovementEvent(ctx context.Context, tenantID string, in construction.RecordMovementInput) (construction.MovementEvent, bool, error)
	AttachMovementAlert(ctx context.Context, tenantID, eventID, alertID string) error
}

// AlertCreator creates alerts for movement cases.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// SiteWorker emits after-hours / unauthorized-exit movement events (O13 CX2).
type SiteWorker struct {
	Pool             *pgxpool.Pool
	Svc              SiteService
	Alerts           AlertCreator
	Bus              eventbus.Bus
	Log              *slog.Logger
	ClaimIdempotency func(ctx context.Context, consumer, key string) (bool, error)
	// Filter optionally caches tenant construction entitlement (TSO S7.2).
	Filter *verticalfilter.Gate
}

func (w *SiteWorker) claim(ctx context.Context, consumer, key string) (bool, error) {
	if w.ClaimIdempotency != nil {
		return w.ClaimIdempotency(ctx, consumer, key)
	}
	if w.Pool == nil {
		return true, nil
	}
	return outbox.ClaimIdempotency(ctx, w.Pool, consumer, key)
}

func (w *SiteWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if w.Svc == nil || evt.TenantID == "" {
		return nil
	}
	switch evt.Type {
	case eventbus.TypeGeofenceExited:
		return w.handleGeofenceExited(ctx, evt)
	case eventbus.TypePositionReceived:
		return w.handlePosition(ctx, evt)
	default:
		return nil
	}
}

func (w *SiteWorker) tenantHasConstruction(ctx context.Context, tenantID string) (bool, error) {
	if w.Filter != nil {
		return w.Filter.TenantEntitled(ctx, tenantID, billing.EntitlementConstruction)
	}
	return w.Svc.TenantHasConstruction(ctx, tenantID)
}

func (w *SiteWorker) handleGeofenceExited(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := w.claim(ctx, ConsumerConstructionSite, evt.IdempotencyKey+":cx.exit")
	if err != nil || !ok {
		return err
	}
	entitled, err := w.tenantHasConstruction(ctx, evt.TenantID)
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
	a, found, err := w.Svc.FindActiveAssignment(ctx, evt.TenantID, vehicleID, at)
	if err != nil || !found {
		return err
	}
	if a.GeofenceID != geofenceID {
		return nil
	}
	lat, lng := floatPtr(evt.Payload["lat"]), floatPtr(evt.Payload["lng"])
	dedupe := fmt.Sprintf("cx.exit:%s:%s:%s", a.ID, geofenceID, evt.IdempotencyKey)
	detail := map[string]any{"geofenceId": geofenceID, "worksiteId": a.WorksiteID}
	if lat != nil {
		detail["lat"] = *lat
	}
	if lng != nil {
		detail["lng"] = *lng
	}
	return w.emit(ctx, evt.TenantID, a, construction.KindUnauthorizedSiteExit,
		eventbus.TypeConstructionUnauthorizedExit, "unauthorized_site_exit",
		alerts.SeverityWarning, dedupe, geofenceID, lat, lng, detail, at)
}

func (w *SiteWorker) handlePosition(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	entitled, err := w.tenantHasConstruction(ctx, evt.TenantID)
	if err != nil || !entitled {
		return err
	}
	at := evt.OccurredAt.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	a, found, err := w.Svc.FindActiveAssignment(ctx, evt.TenantID, vehicleID, at)
	if err != nil || !found {
		return err
	}
	if construction.InSchedule(a.ScheduleStart, a.ScheduleEnd, a.Timezone, at) {
		return nil
	}
	speed, _ := asFloat(evt.Payload["speedKmh"])
	if speed == nil {
		speed, _ = asFloat(evt.Payload["speed"])
	}
	moving := speed != nil && *speed > vehicles.MovingSpeedKmh
	if !moving {
		return nil
	}
	bucket := at.Truncate(15 * time.Minute).Format(time.RFC3339)
	ok, err := w.claim(ctx, ConsumerConstructionSite, "cx.ah:"+a.ID+":"+bucket)
	if err != nil || !ok {
		return err
	}
	lat, lng := floatPtr(evt.Payload["lat"]), floatPtr(evt.Payload["lng"])
	dedupe := fmt.Sprintf("cx.afterhours:%s:%s", a.ID, bucket)
	detail := map[string]any{
		"worksiteId":    a.WorksiteID,
		"scheduleStart": a.ScheduleStart,
		"scheduleEnd":   a.ScheduleEnd,
		"timezone":      a.Timezone,
		"speedKmh":      *speed,
	}
	if lat != nil {
		detail["lat"] = *lat
	}
	if lng != nil {
		detail["lng"] = *lng
	}
	return w.emit(ctx, evt.TenantID, a, construction.KindAfterHoursMovement,
		eventbus.TypeConstructionAfterHoursMovement, "after_hours_movement",
		alerts.SeverityWarning, dedupe, a.GeofenceID, lat, lng, detail, at)
}

func (w *SiteWorker) emit(
	ctx context.Context,
	tenantID string,
	a construction.ActiveAssignment,
	kind string,
	evtType eventbus.Type,
	alertType string,
	sev alerts.Severity,
	dedupe, geofenceID string,
	lat, lng *float64,
	detail map[string]any,
	at time.Time,
) error {
	ev, created, err := w.Svc.RecordMovementEvent(ctx, tenantID, construction.RecordMovementInput{
		VehicleID: a.VehicleID, WorksiteID: a.WorksiteID, GeofenceID: geofenceID,
		AssignmentID: a.ID, Kind: kind, Lat: lat, Lng: lng, Detail: detail,
		DedupeKey: dedupe, OccurredAt: at,
	})
	if err != nil || !created {
		return err
	}
	payload := map[string]any{
		"eventId":      ev.ID,
		"vehicleId":    a.VehicleID,
		"siteId":       a.WorksiteID,
		"worksiteId":   a.WorksiteID,
		"geofenceId":   geofenceID,
		"assignmentId": a.ID,
		"kind":         kind,
		"at":           at.Format(time.RFC3339Nano),
	}
	if lat != nil {
		payload["lat"] = *lat
	}
	if lng != nil {
		payload["lng"] = *lng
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
		_ = w.Svc.AttachMovementAlert(ctx, tenantID, ev.ID, al.ID)
		payload["alertId"] = al.ID
		_ = w.publish(ctx, eventbus.TypeAlertCreated, tenantID, al.ID+":"+string(evtType), map[string]any{
			"alertId": al.ID, "type": alertType, "vehicleId": a.VehicleID,
			"worksiteId": a.WorksiteID, "eventId": ev.ID,
		})
	}
	return w.publish(ctx, evtType, tenantID, dedupe, payload)
}

func (w *SiteWorker) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: ConsumerConstructionSite, Payload: payload,
	})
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
