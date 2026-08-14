package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	alertspg "github.com/ostoul/ostoul-api/internal/alerts/postgres"
	"github.com/ostoul/ostoul-api/internal/coldchain"
	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/internal/telemetry"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// Service implements coldchain.Service (O13 CC0).
type Service struct {
	Pool   *pgxpool.Pool
	Bus    eventbus.Bus
	Alerts *alertspg.AlertRepo
}

func (s *Service) publish(ctx context.Context, typ eventbus.Type, tenantID, idem string, payload map[string]any) {
	if s.Bus == nil {
		return
	}
	_ = s.Bus.Publish(ctx, eventbus.Envelope{
		Type:           typ,
		TenantID:       tenantID,
		OccurredAt:     time.Now().UTC(),
		IdempotencyKey: idem,
		Producer:       "coldchain",
		Payload:        payload,
	})
}

func normalizeChannel(ch string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(ch)) {
	case "", telemetry.ChannelTempC, "temp", "temperature":
		return telemetry.ChannelTempC, nil
	case telemetry.ChannelHumidityPct, "humidity", "hum":
		return telemetry.ChannelHumidityPct, nil
	case telemetry.ChannelDoorOpen, "door":
		return telemetry.ChannelDoorOpen, nil
	default:
		return "", apperr.Validation("unsupported channel", apperr.FieldIssue{
			Field: "channel", Issue: "must be temp_c, humidity_pct, or door_open",
		})
	}
}

func (s *Service) Series(ctx context.Context, tenantID string, opts coldchain.SeriesOpts) (coldchain.Series, error) {
	vehicleID := strings.TrimSpace(opts.VehicleID)
	if vehicleID == "" {
		return coldchain.Series{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	channel, err := normalizeChannel(opts.Channel)
	if err != nil {
		return coldchain.Series{}, err
	}
	if channel == telemetry.ChannelDoorOpen {
		return coldchain.Series{}, apperr.Validation("door_open series not supported; use live", apperr.FieldIssue{Field: "channel", Issue: "use temp_c or humidity_pct"})
	}
	from, to := opts.From, opts.To
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-24 * time.Hour)
	}
	bucketDur, bucketLabel, err := telemetry.ParseBucketDuration(opts.Bucket)
	if err != nil {
		return coldchain.Series{}, err
	}

	var exists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		vehicleID, tenantID).Scan(&exists); err != nil {
		return coldchain.Series{}, err
	}
	if !exists {
		return coldchain.Series{}, apperr.NotFound("vehicle")
	}

	out := coldchain.Series{
		VehicleID:     vehicleID,
		Channel:       channel,
		From:          from,
		To:            to,
		Bucket:        bucketLabel,
		Points:        []telemetry.SeriesPoint{},
		DoorIntervals: []telemetry.DoorInterval{},
		Excursions:    []coldchain.SeriesExcursion{},
	}

	var current *float64
	var currentAt *time.Time
	switch channel {
	case telemetry.ChannelTempC:
		_ = s.Pool.QueryRow(ctx, `
			SELECT temp_c, temp_updated_at FROM vehicle_current_state
			WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&current, &currentAt)
	case telemetry.ChannelHumidityPct:
		_ = s.Pool.QueryRow(ctx, `
			SELECT humidity_pct, humidity_updated_at FROM vehicle_current_state
			WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(&current, &currentAt)
	}
	out.Current = current
	out.CurrentUpdatedAt = currentAt
	out.Silent = telemetry.SensorSilent(currentAt, time.Now().UTC(), telemetry.DefaultSensorSilentAfter)

	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(BOOL_OR(dm.cap_temp), false)
		FROM vehicles v
		LEFT JOIN devices d ON d.tenant_id = v.tenant_id AND (
			d.id = NULLIF(v.device_id, '') OR d.vehicle_id = v.id
		)
		LEFT JOIN device_models dm ON dm.tenant_id = v.tenant_id AND dm.name = d.model
		WHERE v.id=$1 AND v.tenant_id=$2`, vehicleID, tenantID).Scan(&out.CapTemp)

	_ = s.Pool.QueryRow(ctx, `
		SELECT t.min_value, t.max_value
		FROM coldchain_channels c
		JOIN coldchain_thresholds t ON t.tenant_id = c.tenant_id AND t.channel_id = c.id
		WHERE c.tenant_id=$1 AND c.vehicle_id=$2 AND c.channel_key=$3 AND c.enabled
		LIMIT 1`, tenantID, vehicleID, channel).Scan(&out.ThresholdMin, &out.ThresholdMax)

	keys := append(append([]string{}, telemetry.AttrKeys(channel)...), telemetry.AttrKeys(telemetry.ChannelDoorOpen)...)
	rows, err := s.Pool.Query(ctx, `
		SELECT recorded_at, attributes
		FROM positions
		WHERE tenant_id=$1 AND vehicle_id=$2
		  AND recorded_at >= $3 AND recorded_at < $4
		  AND attributes ?| $5::text[]
		ORDER BY recorded_at ASC
		LIMIT 20000`, tenantID, vehicleID, from, to, keys)
	if err != nil {
		return coldchain.Series{}, err
	}
	defer rows.Close()

	var samples []telemetry.FloatSample
	var doorSamples []telemetry.DoorSample
	for rows.Next() {
		var at time.Time
		var raw []byte
		if err := rows.Scan(&at, &raw); err != nil {
			return coldchain.Series{}, err
		}
		var attrs map[string]any
		if err := json.Unmarshal(raw, &attrs); err != nil {
			continue
		}
		if v := telemetry.ExtractFloat(channel, attrs); v != nil {
			samples = append(samples, telemetry.FloatSample{At: at, Value: *v})
		}
		if d := telemetry.DoorOpen(attrs); d != nil {
			doorSamples = append(doorSamples, telemetry.DoorSample{At: at, Open: *d})
		}
	}
	if err := rows.Err(); err != nil {
		return coldchain.Series{}, err
	}
	out.Points = telemetry.BucketFloatSamples(samples, bucketDur)
	if out.Points == nil {
		out.Points = []telemetry.SeriesPoint{}
	}
	out.DoorIntervals = telemetry.MergeDoorIntervals(doorSamples, bucketDur)
	if out.DoorIntervals == nil {
		out.DoorIntervals = []telemetry.DoorInterval{}
	}

	excursions, err := s.ListExcursions(ctx, tenantID, coldchain.ListExcursionsOpts{
		VehicleID: vehicleID, From: from, To: to, Limit: 100,
	})
	if err != nil {
		return coldchain.Series{}, err
	}
	for _, e := range excursions {
		if e.ChannelKey != channel && e.ChannelKey != "" {
			continue
		}
		end := out.To
		if e.EndedAt != nil {
			end = *e.EndedAt
		}
		start := e.StartedAt
		if e.OpenedAt != nil {
			start = *e.OpenedAt
		}
		out.Excursions = append(out.Excursions, coldchain.SeriesExcursion{
			ID: e.ID, ChannelKey: e.ChannelKey, Status: e.Status,
			StartedAt: e.StartedAt, OpenedAt: e.OpenedAt, EndedAt: e.EndedAt,
			DoorOpen: doorOverlaps(out.DoorIntervals, start, end),
		})
	}
	return out, nil
}

func doorOverlaps(intervals []telemetry.DoorInterval, from, to time.Time) bool {
	if to.Before(from) {
		from, to = to, from
	}
	for _, d := range intervals {
		if d.To.Before(from) || d.From.After(to) {
			continue
		}
		return true
	}
	return false
}

func (s *Service) Live(ctx context.Context, tenantID, vehicleID string) (coldchain.Live, error) {
	vehicleID = strings.TrimSpace(vehicleID)
	if vehicleID == "" {
		return coldchain.Live{}, apperr.Validation("vehicleId required", apperr.FieldIssue{Field: "vehicleId", Issue: "required"})
	}
	var exists bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM vehicles WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL)`,
		vehicleID, tenantID).Scan(&exists); err != nil {
		return coldchain.Live{}, err
	}
	if !exists {
		return coldchain.Live{}, apperr.NotFound("vehicle")
	}

	now := time.Now().UTC()
	out := coldchain.Live{VehicleID: vehicleID, Channels: []coldchain.LiveChannel{}}
	_ = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(BOOL_OR(dm.cap_temp), false)
		FROM vehicles v
		LEFT JOIN devices d ON d.tenant_id = v.tenant_id AND (
			d.id = NULLIF(v.device_id, '') OR d.vehicle_id = v.id
		)
		LEFT JOIN device_models dm ON dm.tenant_id = v.tenant_id AND dm.name = d.model
		WHERE v.id=$1 AND v.tenant_id=$2`, vehicleID, tenantID).Scan(&out.CapTemp)

	var temp, humidity, hours *float64
	var door *bool
	var tempAt, humAt, doorAt, hoursAt *time.Time
	_ = s.Pool.QueryRow(ctx, `
		SELECT temp_c, temp_updated_at, humidity_pct, humidity_updated_at,
		       door_open, door_open_updated_at, engine_hours, engine_hours_updated_at
		FROM vehicle_current_state
		WHERE tenant_id=$1 AND vehicle_id=$2`, tenantID, vehicleID).Scan(
		&temp, &tempAt, &humidity, &humAt, &door, &doorAt, &hours, &hoursAt)

	out.Channels = append(out.Channels,
		coldchain.LiveChannel{
			Channel: telemetry.ChannelTempC, Value: temp, UpdatedAt: tempAt,
			Silent: telemetry.SensorSilent(tempAt, now, telemetry.DefaultSensorSilentAfter),
		},
		coldchain.LiveChannel{
			Channel: telemetry.ChannelHumidityPct, Value: humidity, UpdatedAt: humAt,
			Silent: telemetry.SensorSilent(humAt, now, telemetry.DefaultSensorSilentAfter),
		},
		coldchain.LiveChannel{
			Channel: telemetry.ChannelDoorOpen, BoolValue: door, UpdatedAt: doorAt,
			Silent: telemetry.SensorSilent(doorAt, now, telemetry.DefaultSensorSilentAfter),
		},
		coldchain.LiveChannel{
			Channel: telemetry.ChannelEngineHours, Value: hours, UpdatedAt: hoursAt,
			Silent: telemetry.SensorSilent(hoursAt, now, telemetry.DefaultSensorSilentAfter),
		},
	)
	return out, nil
}
