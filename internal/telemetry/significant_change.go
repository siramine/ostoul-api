package telemetry

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/geo"
)

// Default significant-change thresholds (plan D6).
const (
	DefaultHistoryMoveM         = 25.0
	DefaultHistorySpeedDeltaKmh = 3.0
	DefaultHistoryHeartbeat     = 10 * time.Minute
)

// HistorySample is the last persisted history fix used by the S5 gate.
type HistorySample struct {
	Lat      float64
	Lng      float64
	SpeedKmh float64
	Ignition *bool
	At       time.Time
	Attrs    map[string]any
}

// HistoryGateConfig tunes OSTOUL_HISTORY_SIGNIFICANT_CHANGE thresholds.
type HistoryGateConfig struct {
	MoveM         float64
	SpeedDeltaKmh float64
	Heartbeat     time.Duration
}

func (c HistoryGateConfig) withDefaults() HistoryGateConfig {
	if c.MoveM <= 0 {
		c.MoveM = DefaultHistoryMoveM
	}
	if c.SpeedDeltaKmh <= 0 {
		c.SpeedDeltaKmh = DefaultHistorySpeedDeltaKmh
	}
	if c.Heartbeat <= 0 {
		c.Heartbeat = DefaultHistoryHeartbeat
	}
	return c
}

// SignificantHistoryChange reports whether cur should become a history sample (D6).
// havePrev false → always sample (first fix).
func SignificantHistoryChange(prev HistorySample, havePrev bool, cur Position, cfg HistoryGateConfig) bool {
	cfg = cfg.withDefaults()
	if !havePrev {
		return true
	}
	at := cur.RecordedAt
	if at.IsZero() {
		at = cur.ReceivedAt
	}
	if !prev.At.IsZero() && !at.IsZero() && at.Sub(prev.At) >= cfg.Heartbeat {
		return true
	}
	if geo.HaversineM(prev.Lat, prev.Lng, cur.Lat, cur.Lng) >= cfg.MoveM {
		return true
	}
	if math.Abs(cur.SpeedKmh-prev.SpeedKmh) >= cfg.SpeedDeltaKmh {
		return true
	}
	if ignitionChanged(prev.Ignition, cur.Ignition) {
		return true
	}
	if historySensorChanged(prev.Attrs, cur.Attributes) {
		return true
	}
	return false
}

func ignitionChanged(prev, cur *bool) bool {
	if prev == nil && cur == nil {
		return false
	}
	if prev == nil || cur == nil {
		return true
	}
	return *prev != *cur
}

// historySensorKeys are allowlisted keys whose change forces a history sample.
var historySensorKeys = []string{
	"motion", "motionState",
	"fuelLevel", "fuel_level", "fuel_level_pct", "fuelPercent", "fuel_pct", "fuel", "io89", "io90",
	"temp", "temperature", "tempC", "temp_c", "temp1", "temperature1",
	"humidity", "hum", "humidity_pct", "humidityPercent",
	"door", "doorOpen", "door_open", "io_door",
	"engineHours", "engine_hours", "hours", "engineHour", "io449",
	"batteryLevel", "battery_pct", "batteryPercent", "battery_level", "io113",
	"ext_power", "external_power", "extPower", "charge",
	"power", "ext_voltage", "externalVoltage", "external_voltage", "io66",
	"dtcs", "dtc", "faultCodes", "fault_codes", "obdDtc", "obd_dtc",
}

func historySensorChanged(prev, cur map[string]any) bool {
	for _, k := range historySensorKeys {
		pv, pok := lookupAttr(prev, k)
		cv, cok := lookupAttr(cur, k)
		if !pok && !cok {
			continue
		}
		if !pok || !cok {
			return true
		}
		if attrValueKey(pv) != attrValueKey(cv) {
			return true
		}
	}
	return false
}

func attrValueKey(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case bool:
		if t {
			return "b1"
		}
		return "b0"
	case float64:
		return "f:" + strconv.FormatFloat(t, 'f', 4, 64)
	case float32:
		return "f:" + strconv.FormatFloat(float64(t), 'f', 4, 64)
	case int:
		return "i:" + strconv.Itoa(t)
	case int64:
		return "i:" + strconv.FormatInt(t, 10)
	case string:
		return "s:" + t
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			parts = append(parts, attrValueKey(x))
		}
		sort.Strings(parts)
		return "a:" + strings.Join(parts, ",")
	default:
		return "x"
	}
}
