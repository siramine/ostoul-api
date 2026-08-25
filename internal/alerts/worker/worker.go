package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerAlerts = "alerts"

type AlertWorker struct {
	Pool         *pgxpool.Pool
	Alerts       *alertspg.AlertRepo
	Bus          eventbus.Bus
	DefaultLimit float64
	// RulesCache TTL-caches active alert rules per tenant (nil = no cache).
	RulesCache *ttlcache.Cache[[]ruleRow]
}

// EnableRulesCache installs a tenant TTL cache for alert rules.
// Keep TTL short so disable/enable via API takes effect quickly (API and worker
// are separate processes; in-process invalidation is not shared). Prefer
// alert.rules_changed invalidation; TTL is a safety net only.
func (w *AlertWorker) EnableRulesCache(ttl time.Duration) {
	if w == nil {
		return
	}
	if ttl <= 0 {
		ttl = 2 * time.Second
	}
	w.RulesCache = ttlcache.New[[]ruleRow](ttl)
}

type ruleRow struct {
	ID        string
	RuleType  string
	Threshold float64
}

func (w *AlertWorker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	switch evt.Type {
	case eventbus.TypePositionReceived:
		return w.handlePosition(ctx, evt)
	case eventbus.TypeGeofenceEntered, eventbus.TypeGeofenceExited:
		return w.handleGeofence(ctx, evt)
	case eventbus.TypeDeviceOffline:
		return w.handleOffline(ctx, evt)
	case eventbus.TypeAlertRulesChanged:
		if w.RulesCache != nil && evt.TenantID != "" {
			w.RulesCache.Delete(evt.TenantID)
		}
		return nil
	default:
		return nil
	}
}

func (w *AlertWorker) handlePosition(ctx context.Context, evt eventbus.Envelope) error {
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" {
		return nil
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts, evt.IdempotencyKey)
	if err != nil || !ok {
		return err
	}
	rules, err := w.loadRules(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	speed, _ := asFloat(evt.Payload["speedKmh"])
	for _, rule := range rules {
		switch rule.RuleType {
		case "overspeed":
			if err := w.evalOverspeed(ctx, evt, rule, vehicleID, speed); err != nil {
				return err
			}
		case "idle_timeout":
			if err := w.evalIdle(ctx, evt, rule, vehicleID, speed); err != nil {
				return err
			}
		case "harsh_braking":
			if err := w.evalHarsh(ctx, evt, rule, vehicleID, speed); err != nil {
				return err
			}
		case "battery_low":
			if err := w.evalBatteryLow(ctx, evt, rule, vehicleID); err != nil {
				return err
			}
		case "ext_power_lost":
			if err := w.evalExtPowerLost(ctx, evt, rule, vehicleID); err != nil {
				return err
			}
		case "fuel_sudden_drop":
			if err := w.evalFuelSuddenDrop(ctx, evt, rule, vehicleID, speed); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *AlertWorker) evalOverspeed(ctx context.Context, evt eventbus.Envelope, rule ruleRow, vehicleID string, speed float64) error {
	limit := rule.Threshold
	if limit <= 0 {
		limit = w.DefaultLimit
	}
	if limit <= 0 {
		limit = 120
	}
	if speed <= limit {
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
	if err != nil || !okActive {
		return err
	}
	// One overspeed alert per position event (already claimed); still dedupe per rule+vehicle+hour.
	dedupe := fmt.Sprintf("%s:%s:%s:%s", evt.IdempotencyKey, rule.ID, vehicleID, "os")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts+":rule", dedupe)
	if err != nil || !ok {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityWarning,
		Type:      "overspeed",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "speedKmh": speed, "limitKmh": limit, "ruleId": rule.ID,
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeOverspeed), payload)
	return w.publish(ctx, eventbus.TypeOverspeed, evt.TenantID, a.ID, payload)
}

func (w *AlertWorker) evalIdle(ctx context.Context, evt eventbus.Envelope, rule ruleRow, vehicleID string, speed float64) error {
	if vehicleID == "" || speed > 5 {
		return nil
	}
	minutes := rule.Threshold
	if minutes <= 0 {
		minutes = 15
	}
	var lastMoving time.Time
	err := w.Pool.QueryRow(ctx, `
		SELECT COALESCE(max(recorded_at), to_timestamp(0))
		FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND speed_kmh > 5`,
		evt.TenantID, vehicleID).Scan(&lastMoving)
	if err != nil {
		return err
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if lastMoving.IsZero() || lastMoving.Unix() == 0 {
		// No prior moving sample — use earliest recent idle sample age.
		_ = w.Pool.QueryRow(ctx, `
			SELECT COALESCE(min(recorded_at), $3)
			FROM positions
			WHERE tenant_id=$1 AND vehicle_id=$2 AND recorded_at > now() - interval '24 hours'`,
			evt.TenantID, vehicleID, at).Scan(&lastMoving)
	}
	if at.Sub(lastMoving) < time.Duration(minutes)*time.Minute {
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
	if err != nil || !okActive {
		return err
	}
	// Cool down: one idle alert per vehicle per rule per hour.
	hourKey := at.UTC().Format("2006-01-02T15")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts+":idle", rule.ID+":"+vehicleID+":"+hourKey)
	if err != nil || !ok {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityInfo,
		Type:      "idle_timeout",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "idleMinutes": minutes, "ruleId": rule.ID, "type": "idle_timeout",
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeAlertCreated), payload)
	return w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload)
}

func (w *AlertWorker) evalHarsh(ctx context.Context, evt eventbus.Envelope, rule ruleRow, vehicleID string, speed float64) error {
	if vehicleID == "" {
		return nil
	}
	dropMin := rule.Threshold
	if dropMin < 10 {
		dropMin = 30 // seed threshold=1 means "enabled"; require meaningful deceleration
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var prevSpeed float64
	var prevAt time.Time
	err := w.Pool.QueryRow(ctx, `
		SELECT speed_kmh, recorded_at FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2 AND recorded_at < $3
		ORDER BY recorded_at DESC LIMIT 1`,
		evt.TenantID, vehicleID, at).Scan(&prevSpeed, &prevAt)
	if err != nil {
		return nil // no prior sample
	}
	if at.Sub(prevAt) > 15*time.Second {
		return nil
	}
	if prevSpeed-speed < dropMin {
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
	if err != nil || !okActive {
		return err
	}
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts+":harsh", evt.IdempotencyKey+":"+rule.ID)
	if err != nil || !ok {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityCritical,
		Type:      "harsh_braking",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "fromSpeedKmh": prevSpeed, "toSpeedKmh": speed, "ruleId": rule.ID, "type": "harsh_braking",
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeAlertCreated), payload)
	return w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload)
}

func (w *AlertWorker) handleOffline(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts, evt.IdempotencyKey+":offline")
	if err != nil || !ok {
		return err
	}
	rules, err := w.loadRules(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	deviceID, _ := evt.Payload["deviceId"].(string)
	var vehicleID string
	if deviceID != "" {
		_ = w.Pool.QueryRow(ctx, `
			SELECT COALESCE(vehicle_id, '') FROM devices WHERE id=$1 AND tenant_id=$2`,
			deviceID, evt.TenantID).Scan(&vehicleID)
	}
	for _, rule := range rules {
		if rule.RuleType != "offline" {
			continue
		}
		okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
		if err != nil {
			return err
		}
		if !okActive {
			continue
		}
		a, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  evt.TenantID,
			Severity:  alerts.SeverityWarning,
			Type:      "offline",
			VehicleID: vehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		payload := map[string]any{
			"alertId": a.ID, "deviceId": deviceID, "vehicleId": vehicleID, "ruleId": rule.ID, "type": "offline",
		}
		_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeAlertCreated), payload)
		if err := w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload); err != nil {
			return err
		}
	}
	return nil
}

func (w *AlertWorker) handleGeofence(ctx context.Context, evt eventbus.Envelope) error {
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts, evt.IdempotencyKey+":alert")
	if err != nil || !ok {
		return err
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	geofenceID, _ := evt.Payload["geofenceId"].(string)
	if vehicleID == "" || geofenceID == "" {
		return nil
	}
	alertType := "geofence_exit"
	sev := alerts.SeverityInfo
	if evt.Type == eventbus.TypeGeofenceEntered {
		alertType = "geofence_enter"
	}
	rules, err := w.loadRules(ctx, evt.TenantID)
	if err != nil {
		return err
	}
	var matched *ruleRow
	for i := range rules {
		if rules[i].RuleType == alertType {
			matched = &rules[i]
			break
		}
	}
	if matched == nil {
		// No configurable rule → no alert (unify always-on geofence alerts).
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, matched.ID)
	if err != nil || !okActive {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  sev,
		Type:      alertType,
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId":    a.ID,
		"geofenceId": geofenceID,
		"vehicleId":  vehicleID,
		"ruleId":     matched.ID,
		"type":       alertType,
		"at":         evt.OccurredAt,
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(evt.Type), payload)
	return w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload)
}

func (w *AlertWorker) evalBatteryLow(ctx context.Context, evt eventbus.Envelope, rule ruleRow, vehicleID string) error {
	if vehicleID == "" {
		return nil
	}
	pct := batteryPctFromEvent(ctx, w.Pool, evt)
	if pct == nil {
		return nil
	}
	floor := rule.Threshold
	if floor <= 0 {
		floor = 20
	}
	if *pct > floor {
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
	if err != nil || !okActive {
		return err
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	hourKey := at.UTC().Format("2006-01-02T15")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts+":batt", rule.ID+":"+vehicleID+":"+hourKey)
	if err != nil || !ok {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityWarning,
		Type:      "battery_low",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "batteryPct": *pct, "threshold": floor,
		"ruleId": rule.ID, "type": "battery_low",
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeAlertCreated), payload)
	return w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload)
}

func (w *AlertWorker) evalExtPowerLost(ctx context.Context, evt eventbus.Envelope, rule ruleRow, vehicleID string) error {
	if vehicleID == "" {
		return nil
	}
	on := extPowerFromEvent(ctx, w.Pool, evt)
	if on == nil || *on {
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
	if err != nil || !okActive {
		return err
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	hourKey := at.UTC().Format("2006-01-02T15")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts+":pwr", rule.ID+":"+vehicleID+":"+hourKey)
	if err != nil || !ok {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityCritical,
		Type:      "ext_power_lost",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	payload := map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "ruleId": rule.ID, "type": "ext_power_lost",
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeAlertCreated), payload)
	return w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload)
}

const fuelDropLookback = 15 * time.Minute

func (w *AlertWorker) evalFuelSuddenDrop(ctx context.Context, evt eventbus.Envelope, rule ruleRow, vehicleID string, speed float64) error {
	if vehicleID == "" {
		return nil
	}
	newPct := telemetry.FuelLevelPct(attrsFromPayload(evt.Payload))
	if newPct == nil {
		return nil
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	prevPct, err := priorFuelLevelPct(ctx, w.Pool, evt.TenantID, vehicleID, at, fuelDropLookback, *newPct)
	if err != nil || prevPct == nil {
		return err
	}
	drop := *prevPct - *newPct
	threshold := rule.Threshold
	if threshold <= 0 {
		threshold = 15
	}
	if drop < threshold {
		return nil
	}
	okActive, err := w.ruleStillActive(ctx, evt.TenantID, rule.ID)
	if err != nil || !okActive {
		return err
	}
	hourKey := at.UTC().Format("2006-01-02T15")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerAlerts+":fuel", rule.ID+":"+vehicleID+":"+hourKey)
	if err != nil || !ok {
		return err
	}
	lat, lng := coordsFromPayload(evt.Payload)
	a, err := w.Alerts.Create(ctx, alerts.Alert{
		TenantID:  evt.TenantID,
		Severity:  alerts.SeverityCritical,
		Type:      "fuel_sudden_drop",
		VehicleID: vehicleID,
		Status:    alerts.StatusActive,
		CreatedAt: time.Now().UTC(),
		Lat:       lat,
		Lng:       lng,
	})
	if err != nil {
		return err
	}
	stationary := speed <= 5
	payload := map[string]any{
		"alertId": a.ID, "vehicleId": vehicleID, "ruleId": rule.ID, "type": "fuel_sudden_drop",
		"fromPct": *prevPct, "toPct": *newPct, "dropPct": drop, "threshold": threshold,
		"stationary": stationary,
	}
	if lat != nil && lng != nil {
		payload["lat"], payload["lng"] = *lat, *lng
	}
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeFuelProbeDrop), payload)
	_ = w.enqueueWebhooks(ctx, evt.TenantID, string(eventbus.TypeAlertCreated), payload)
	if err := w.publish(ctx, eventbus.TypeFuelProbeDrop, evt.TenantID, a.ID+":drop", payload); err != nil {
		return err
	}
	return w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, a.ID, payload)
}

// priorFuelLevelPct finds the most recent prior position fuel % within lookback (before at).
// Positions lookback avoids racing VCS dual-write on the same fix. Samples equal to newPct
// are skipped so the just-ingested row is not treated as the previous level.
func priorFuelLevelPct(ctx context.Context, pool *pgxpool.Pool, tenantID, vehicleID string, at time.Time, lookback time.Duration, newPct float64) (*float64, error) {
	if pool == nil || vehicleID == "" {
		return nil, nil
	}
	from := at.Add(-lookback)
	rows, err := pool.Query(ctx, `
		SELECT attributes
		FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND recorded_at >= $3 AND recorded_at <= $4
		  AND attributes ?| array['fuelLevel','fuel_level','fuel_level_pct','fuelPercent','fuel_pct','fuel','io89','io90']
		ORDER BY recorded_at DESC
		LIMIT 40`, tenantID, vehicleID, from, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var attrs map[string]any
		if err := json.Unmarshal(raw, &attrs); err != nil {
			continue
		}
		if pct := telemetry.FuelLevelPct(attrs); pct != nil && *pct != newPct {
			return pct, nil
		}
	}
	return nil, rows.Err()
}

func (w *AlertWorker) loadRules(ctx context.Context, tenantID string) ([]ruleRow, error) {
	if w.RulesCache != nil {
		if cached, ok := w.RulesCache.Get(tenantID); ok {
			return cached, nil
		}
	}
	rows, err := w.Pool.Query(ctx, `
		SELECT id, rule_type, threshold FROM alert_rules
		WHERE tenant_id=$1 AND active=true`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ruleRow
	for rows.Next() {
		var r ruleRow
		if err := rows.Scan(&r.ID, &r.RuleType, &r.Threshold); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		var total int
		if err := w.Pool.QueryRow(ctx, `
			SELECT count(*)::int FROM alert_rules WHERE tenant_id=$1`, tenantID).Scan(&total); err != nil {
			return nil, err
		}
		// Only seed a default overspeed when the tenant has never configured rules.
		// If rules exist but are all disabled, stay empty so generation stops.
		if useDefaultOverspeedFallback(total) {
			limit := w.DefaultLimit
			if limit <= 0 {
				limit = 120
			}
			out = append(out, ruleRow{ID: "default", RuleType: "overspeed", Threshold: limit})
		}
	}
	if w.RulesCache != nil {
		w.RulesCache.Set(tenantID, out)
	}
	return out, nil
}

// ruleStillActive re-checks the DB so disable/delete takes effect even if the
// tenant rules cache is briefly stale (cross-process TTL).
func (w *AlertWorker) ruleStillActive(ctx context.Context, tenantID, ruleID string) (bool, error) {
	if ruleID == "" || ruleID == "default" {
		return true, nil
	}
	var active bool
	err := w.Pool.QueryRow(ctx, `
		SELECT active FROM alert_rules WHERE id=$1 AND tenant_id=$2`, ruleID, tenantID).Scan(&active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return active, nil
}

// useDefaultOverspeedFallback is true only when the tenant has no alert_rules rows at all.
func useDefaultOverspeedFallback(totalRules int) bool {
	return totalRules == 0
}

func (w *AlertWorker) publish(ctx context.Context, t eventbus.Type, tenantID, key string, payload map[string]any) error {
	if w.Bus == nil {
		return nil
	}
	return w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: t, TenantID: tenantID,
		OccurredAt: time.Now().UTC(), IdempotencyKey: key, Producer: ConsumerAlerts,
		Payload: payload,
	})
}

// enqueueWebhooks inserts pending webhook_deliveries for active subscriptions matching eventType.
func (w *AlertWorker) enqueueWebhooks(ctx context.Context, tenantID, eventType string, payload map[string]any) error {
	rows, err := w.Pool.Query(ctx, `
		SELECT id, events FROM webhooks
		WHERE tenant_id=$1 AND active=true`, tenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	raw, _ := json.Marshal(payload)
	for rows.Next() {
		var id, events string
		if err := rows.Scan(&id, &events); err != nil {
			return err
		}
		if !webhookSubscribes(events, eventType) {
			continue
		}
		_, err := w.Pool.Exec(ctx, `
			INSERT INTO webhook_deliveries (id, tenant_id, webhook_id, event_type, payload, status)
			VALUES ($1,$2,$3,$4,$5::jsonb,'pending')`,
			ids.New("whd"), tenantID, id, eventType, string(raw))
		if err != nil {
			return err
		}
	}
	return rows.Err()
}

func webhookSubscribes(eventsCSV, eventType string) bool {
	if eventsCSV == "" || eventsCSV == "*" {
		return true
	}
	start := 0
	for i := 0; i <= len(eventsCSV); i++ {
		if i == len(eventsCSV) || eventsCSV[i] == ',' {
			part := trimSpace(eventsCSV[start:i])
			if part == eventType || part == "*" {
				return true
			}
			start = i + 1
		}
	}
	return false
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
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

// coordsFromPayload reads optional lat/lng from a position or geofence event payload.
func coordsFromPayload(payload map[string]any) (*float64, *float64) {
	lat, okLat := asFloat(payload["lat"])
	lng, okLng := asFloat(payload["lng"])
	if !okLat || !okLng {
		return nil, nil
	}
	return &lat, &lng
}

func attrsFromPayload(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	switch v := payload["attributes"].(type) {
	case map[string]any:
		return v
	default:
		return nil
	}
}

func batteryPctFromEvent(ctx context.Context, pool *pgxpool.Pool, evt eventbus.Envelope) *float64 {
	if pct := attrFloat(attrsFromPayload(evt.Payload), "batteryLevel", "battery_pct", "batteryPercent", "battery_level", "io113"); pct != nil {
		return pct
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" || pool == nil {
		return nil
	}
	var pct *float64
	_ = pool.QueryRow(ctx, `
		SELECT battery_pct FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2`, evt.TenantID, vehicleID).Scan(&pct)
	return pct
}

func extPowerFromEvent(ctx context.Context, pool *pgxpool.Pool, evt eventbus.Envelope) *bool {
	attrs := attrsFromPayload(evt.Payload)
	if on := attrBool(attrs, "ext_power", "external_power", "extPower", "charge"); on != nil {
		return on
	}
	if powerV := attrFloat(attrs, "power", "ext_voltage", "externalVoltage", "external_voltage", "io66"); powerV != nil {
		v := *powerV >= 6
		return &v
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" || pool == nil {
		return nil
	}
	var on *bool
	_ = pool.QueryRow(ctx, `
		SELECT ext_power FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2`, evt.TenantID, vehicleID).Scan(&on)
	return on
}

func attrFloat(attrs map[string]any, keys ...string) *float64 {
	if attrs == nil {
		return nil
	}
	for _, key := range keys {
		if f, ok := asFloat(attrs[key]); ok {
			return &f
		}
	}
	return nil
}

func attrBool(attrs map[string]any, keys ...string) *bool {
	if attrs == nil {
		return nil
	}
	for _, key := range keys {
		v, ok := attrs[key]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case bool:
			return &x
		case float64:
			if x == 0 || x == 1 {
				b := x == 1
				return &b
			}
		case int:
			if x == 0 || x == 1 {
				b := x == 1
				return &b
			}
		}
	}
	return nil
}
