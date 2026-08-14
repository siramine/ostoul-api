package telemetry

import (
	"strings"
	"time"
)

// Sensor channel ids written to vehicle_current_state / used by series helpers (O13 CC0).
const (
	ChannelFuelLevelPct = "fuel_level_pct"
	ChannelTempC        = "temp_c"
	ChannelHumidityPct  = "humidity_pct"
	ChannelDoorOpen     = "door_open"
	ChannelEngineHours  = "engine_hours"
)

// DefaultSensorSilentAfter is the candidate disconnect window (CC0 helper; alert wiring in CC1).
const DefaultSensorSilentAfter = 30 * time.Minute

// AttrKeys returns JSONB attribute keys for SQL attributes ?| array[…] filters (first-match extractors).
func AttrKeys(channel string) []string {
	switch channel {
	case ChannelFuelLevelPct:
		return []string{"fuelLevel", "fuel_level", "fuel_level_pct", "fuelPercent", "fuel_pct", "fuel", "io89", "io90"}
	case ChannelTempC:
		return []string{"temp", "temperature", "tempC", "temp_c", "temp1", "temperature1"}
	case ChannelHumidityPct:
		return []string{"humidity", "hum", "humidity_pct", "humidityPercent"}
	case ChannelDoorOpen:
		return []string{"door", "doorOpen", "door_open", "io_door"}
	case ChannelEngineHours:
		return []string{"engineHours", "engine_hours", "hours", "engineHour", "io449"}
	default:
		return nil
	}
}

// TempC extracts cargo/ambient temperature in °C. Plausible range [-80, 100]; else ignore.
func TempC(attrs map[string]any) *float64 {
	if attrs == nil {
		return nil
	}
	for _, key := range AttrKeys(ChannelTempC) {
		if f, ok := AttrFloat(attrs, key); ok {
			if f >= -80 && f <= 100 {
				return &f
			}
			return nil
		}
	}
	return nil
}

// HumidityPct extracts relative humidity % in [0, 100].
func HumidityPct(attrs map[string]any) *float64 {
	if attrs == nil {
		return nil
	}
	for _, key := range AttrKeys(ChannelHumidityPct) {
		if f, ok := AttrFloat(attrs, key); ok {
			if f >= 0 && f <= 100 {
				return &f
			}
			return nil
		}
	}
	return nil
}

// DoorOpen extracts door status (bool or 0/1).
func DoorOpen(attrs map[string]any) *bool {
	if attrs == nil {
		return nil
	}
	for _, key := range AttrKeys(ChannelDoorOpen) {
		if b, ok := AttrBool(attrs, key); ok {
			return &b
		}
	}
	return nil
}

// EngineHours extracts cumulative engine hours (≥ 0). Rejects absurd values.
func EngineHours(attrs map[string]any) *float64 {
	if attrs == nil {
		return nil
	}
	for _, key := range AttrKeys(ChannelEngineHours) {
		if f, ok := AttrFloat(attrs, key); ok {
			if f >= 0 && f < 1_000_000 {
				return &f
			}
			return nil
		}
	}
	return nil
}

// ExtractFloat returns the float channel value for known float channels (not door_open).
func ExtractFloat(channel string, attrs map[string]any) *float64 {
	switch channel {
	case ChannelFuelLevelPct:
		return FuelLevelPct(attrs)
	case ChannelTempC:
		return TempC(attrs)
	case ChannelHumidityPct:
		return HumidityPct(attrs)
	case ChannelEngineHours:
		return EngineHours(attrs)
	default:
		return nil
	}
}

// AttrBool reads the first present bool / 0|1 attribute among keys.
func AttrBool(attrs map[string]any, keys ...string) (bool, bool) {
	if attrs == nil {
		return false, false
	}
	for _, key := range keys {
		v, ok := lookupAttr(attrs, key)
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case bool:
			return t, true
		case float64:
			if t == 0 || t == 1 {
				return t == 1, true
			}
		case float32:
			if t == 0 || t == 1 {
				return t == 1, true
			}
		case int:
			if t == 0 || t == 1 {
				return t == 1, true
			}
		case int64:
			if t == 0 || t == 1 {
				return t == 1, true
			}
		case string:
			s := strings.ToLower(strings.TrimSpace(t))
			switch s {
			case "1", "true", "yes", "open":
				return true, true
			case "0", "false", "no", "closed":
				return false, true
			}
		}
	}
	return false, false
}

// SensorSilent reports whether last sample is missing or older than maxAge (disconnect candidate).
func SensorSilent(lastUpdated *time.Time, now time.Time, maxAge time.Duration) bool {
	if maxAge <= 0 {
		maxAge = DefaultSensorSilentAfter
	}
	if lastUpdated == nil || lastUpdated.IsZero() {
		return true
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return now.Sub(lastUpdated.UTC()) > maxAge
}
