package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostoul/ostoul-api/internal/alerts"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/verticalfilter"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

const ConsumerColdChain = "coldchain-eval"

// EvalService is the coldchain surface used by the worker.
type EvalService interface {
	ListEvalChannels(ctx context.Context, tenantID, vehicleID string) ([]coldchain.EvalChannel, error)
	GetOpenOrForming(ctx context.Context, tenantID, vehicleID, channelKey string) (coldchain.Excursion, bool, error)
	UpsertForming(ctx context.Context, tenantID string, e coldchain.Excursion) (coldchain.Excursion, error)
	PromoteOpen(ctx context.Context, tenantID, id, alertID string, at time.Time, minObs, maxObs *float64) (coldchain.Excursion, error)
	CloseExcursion(ctx context.Context, tenantID, id string, at time.Time, minObs, maxObs *float64) (coldchain.Excursion, error)
	CancelForming(ctx context.Context, tenantID, id string) error
	UpdateObserved(ctx context.Context, tenantID, id string, minObs, maxObs *float64) error
}

// AlertCreator creates alert rows.
type AlertCreator interface {
	Create(ctx context.Context, a alerts.Alert) (alerts.Alert, error)
}

// Worker evaluates cold-chain thresholds on position.received (O13 CC1).
type Worker struct {
	Pool   *pgxpool.Pool
	CC     EvalService
	Alerts AlertCreator
	Bus    eventbus.Bus
	Log    *slog.Logger
	// Filter optionally skips vehicles without cold channels (TSO S7.2).
	Filter *verticalfilter.Gate
}

func (w *Worker) Handle(ctx context.Context, evt eventbus.Envelope) error {
	if evt.Type != eventbus.TypePositionReceived {
		return nil
	}
	vehicleID, _ := evt.Payload["vehicleId"].(string)
	if vehicleID == "" || evt.TenantID == "" || w.CC == nil {
		return nil
	}
	if w.Filter != nil {
		ok, err := w.Filter.ColdRelevant(ctx, evt.TenantID, vehicleID)
		if err != nil || !ok {
			return err
		}
	}
	at := evt.OccurredAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	attrs := attrsFromPayload(evt.Payload)
	channels, err := w.CC.ListEvalChannels(ctx, evt.TenantID, vehicleID)
	if err != nil {
		return err
	}
	// No cold-chain channels → pure no-op (TSO S4.1); door/disconnect claims never fire.
	if len(channels) == 0 {
		return nil
	}
	if err := w.evalDoor(ctx, evt, vehicleID, at, attrs, true); err != nil {
		return err
	}
	for _, ch := range channels {
		if ch.ChannelKey == telemetry.ChannelDoorOpen {
			continue
		}
		val := telemetry.ExtractFloat(ch.ChannelKey, attrs)
		if val == nil {
			if err := w.evalDisconnect(ctx, evt, vehicleID, ch, at); err != nil {
				return err
			}
			continue
		}
		if err := w.evalThreshold(ctx, evt, vehicleID, at, ch, *val); err != nil {
			return err
		}
	}
	return nil
}

func (w *Worker) evalThreshold(ctx context.Context, evt eventbus.Envelope, vehicleID string, at time.Time, ch coldchain.EvalChannel, value float64) error {
	breach := coldchain.OutOfRange(value, ch.Threshold.MinValue, ch.Threshold.MaxValue)
	cur, ok, err := w.CC.GetOpenOrForming(ctx, evt.TenantID, vehicleID, ch.ChannelKey)
	if err != nil {
		return err
	}
	if !breach {
		if !ok {
			return nil
		}
		if cur.Status == coldchain.StatusForming {
			return w.CC.CancelForming(ctx, evt.TenantID, cur.ID)
		}
		minO, maxO := coldchain.MergeObserved(value, cur.MinObserved, cur.MaxObserved)
		closed, err := w.CC.CloseExcursion(ctx, evt.TenantID, cur.ID, at, minO, maxO)
		if err != nil {
			return err
		}
		w.publish(ctx, eventbus.TypeColdchainExcursionEnded, evt.TenantID, "cc.end:"+cur.ID+":"+at.Format(time.RFC3339Nano), map[string]any{
			"excursionId": closed.ID, "vehicleId": vehicleID, "channel": ch.ChannelKey, "endedAt": at.UTC().Format(time.RFC3339),
		})
		return nil
	}

	minO, maxO := coldchain.MergeObserved(value, nil, nil)
	if ok {
		minO, maxO = coldchain.MergeObserved(value, cur.MinObserved, cur.MaxObserved)
		_ = w.CC.UpdateObserved(ctx, evt.TenantID, cur.ID, minO, maxO)
		if cur.Status == coldchain.StatusOpen {
			return nil
		}
		dur := ch.Threshold.DurationSec
		if dur <= 0 {
			dur = coldchain.DefaultDurationSec
		}
		if at.Sub(cur.StartedAt) < time.Duration(dur)*time.Second {
			return nil
		}
		return w.openExcursion(ctx, evt, vehicleID, at, ch, cur, minO, maxO, value)
	}

	forming := coldchain.Excursion{
		TenantID:     evt.TenantID,
		VehicleID:    vehicleID,
		ChannelID:    ch.ID,
		ChannelKey:   ch.ChannelKey,
		Status:       coldchain.StatusForming,
		MinObserved:  minO,
		MaxObserved:  maxO,
		ThresholdMin: ch.Threshold.MinValue,
		ThresholdMax: ch.Threshold.MaxValue,
		StartedAt:    at,
	}
	_, err = w.CC.UpsertForming(ctx, evt.TenantID, forming)
	return err
}

func (w *Worker) openExcursion(ctx context.Context, evt eventbus.Envelope, vehicleID string, at time.Time, ch coldchain.EvalChannel, cur coldchain.Excursion, minO, maxO *float64, value float64) error {
	sev := alerts.SeverityWarning
	switch ch.Threshold.Severity {
	case "critical":
		sev = alerts.SeverityCritical
	case "info":
		sev = alerts.SeverityInfo
	}
	alertType := coldchain.AlertTypeForChannel(ch.ChannelKey)
	var alertID string
	if w.Alerts != nil {
		a, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID:  evt.TenantID,
			Severity:  sev,
			Type:      alertType,
			VehicleID: vehicleID,
			Status:    alerts.StatusActive,
			CreatedAt: at,
		})
		if err != nil {
			return err
		}
		alertID = a.ID
		w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, "cc.alert:"+a.ID, map[string]any{
			"alertId": a.ID, "vehicleId": vehicleID, "type": alertType, "ruleId": ch.Threshold.ID,
		})
	}
	opened, err := w.CC.PromoteOpen(ctx, evt.TenantID, cur.ID, alertID, at, minO, maxO)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"excursionId": opened.ID, "vehicleId": vehicleID, "channel": ch.ChannelKey,
		"observed": value, "min": ch.Threshold.MinValue, "max": ch.Threshold.MaxValue,
	}
	w.publish(ctx, eventbus.TypeColdchainExcursionStarted, evt.TenantID, "cc.open:"+opened.ID, payload)
	return nil
}

func (w *Worker) evalDisconnect(ctx context.Context, evt eventbus.Envelope, vehicleID string, ch coldchain.EvalChannel, at time.Time) error {
	if w.Pool == nil {
		return nil
	}
	var updatedAt *time.Time
	switch ch.ChannelKey {
	case telemetry.ChannelTempC:
		_ = w.Pool.QueryRow(ctx, `
			SELECT temp_updated_at FROM vehicle_current_state WHERE tenant_id=$1 AND vehicle_id=$2`,
			evt.TenantID, vehicleID).Scan(&updatedAt)
	case telemetry.ChannelHumidityPct:
		_ = w.Pool.QueryRow(ctx, `
			SELECT humidity_updated_at FROM vehicle_current_state WHERE tenant_id=$1 AND vehicle_id=$2`,
			evt.TenantID, vehicleID).Scan(&updatedAt)
	default:
		return nil
	}
	if !telemetry.SensorSilent(updatedAt, at, telemetry.DefaultSensorSilentAfter) {
		return nil
	}
	hourKey := at.UTC().Format("2006-01-02T15")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerColdChain+":disconnect", evt.TenantID+":"+vehicleID+":"+ch.ChannelKey+":"+hourKey)
	if err != nil || !ok {
		return err
	}
	if w.Alerts != nil {
		a, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID: evt.TenantID, Severity: alerts.SeverityWarning, Type: "sensor_disconnected",
			VehicleID: vehicleID, Status: alerts.StatusActive, CreatedAt: at,
		})
		if err != nil {
			return err
		}
		w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, "cc.disconnect.alert:"+a.ID, map[string]any{
			"alertId": a.ID, "vehicleId": vehicleID, "type": "sensor_disconnected",
		})
	}
	silentFor := 0
	if updatedAt != nil {
		silentFor = int(at.Sub(*updatedAt).Seconds())
	}
	w.publish(ctx, eventbus.TypeColdchainSensorDisconnected, evt.TenantID, "cc.disconnect:"+vehicleID+":"+ch.ChannelKey+":"+hourKey, map[string]any{
		"vehicleId": vehicleID, "channel": ch.ChannelKey, "silentForSec": silentFor,
	})
	return nil
}

func (w *Worker) evalDoor(ctx context.Context, evt eventbus.Envelope, vehicleID string, at time.Time, attrs map[string]any, hasTempEval bool) error {
	if !hasTempEval || w.Pool == nil {
		return nil
	}
	door := telemetry.DoorOpen(attrs)
	if door == nil || !*door {
		return nil
	}
	// CC2: only alert when a temp sample is present on this position (cooling correlation).
	temp := telemetry.TempC(attrs)
	if temp == nil {
		return nil
	}
	hourKey := at.UTC().Format("2006-01-02T15")
	ok, err := outbox.ClaimIdempotency(ctx, w.Pool, ConsumerColdChain+":door", evt.TenantID+":"+vehicleID+":"+hourKey)
	if err != nil || !ok {
		return err
	}
	payload := map[string]any{
		"vehicleId": vehicleID,
		"at":        at.UTC().Format(time.RFC3339),
		"tempC":     *temp,
	}
	if w.Alerts != nil {
		a, err := w.Alerts.Create(ctx, alerts.Alert{
			TenantID: evt.TenantID, Severity: alerts.SeverityWarning, Type: "door_open_while_cooling",
			VehicleID: vehicleID, Status: alerts.StatusActive, CreatedAt: at,
		})
		if err != nil {
			return err
		}
		w.publish(ctx, eventbus.TypeAlertCreated, evt.TenantID, "cc.door.alert:"+a.ID, map[string]any{
			"alertId": a.ID, "vehicleId": vehicleID, "type": "door_open_while_cooling", "tempC": *temp,
		})
	}
	w.publish(ctx, eventbus.TypeColdchainDoorOpen, evt.TenantID, "cc.door:"+vehicleID+":"+hourKey, payload)
	return nil
}

func (w *Worker) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if w.Bus == nil {
		return
	}
	_ = w.Bus.Publish(ctx, eventbus.Envelope{
		ID: ids.New("evt"), Type: typ, TenantID: tenantID, OccurredAt: time.Now().UTC(),
		IdempotencyKey: idem, Producer: ConsumerColdChain, Payload: payload,
	})
}

func attrsFromPayload(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	if raw, ok := payload["attributes"].(map[string]any); ok {
		return raw
	}
	// Flatten known sensor keys from top-level payload (ingest sometimes nests).
	out := map[string]any{}
	for _, k := range append(append(telemetry.AttrKeys(telemetry.ChannelTempC), telemetry.AttrKeys(telemetry.ChannelHumidityPct)...), telemetry.AttrKeys(telemetry.ChannelDoorOpen)...) {
		if v, ok := payload[k]; ok {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
