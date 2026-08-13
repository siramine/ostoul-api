package telemetry

import (
	"encoding/json"
	"strconv"
	"strings"
)

// AttrFloat reads the first present numeric attribute among keys.
func AttrFloat(attrs map[string]any, keys ...string) (float64, bool) {
	if attrs == nil {
		return 0, false
	}
	for _, key := range keys {
		v, ok := lookupAttr(attrs, key)
		if !ok || v == nil {
			continue
		}
		if f, ok := asFloat(v); ok {
			return f, true
		}
	}
	return 0, false
}

// AttrString reads the first present string attribute among keys (supports dotted paths).
func AttrString(attrs map[string]any, keys ...string) (string, bool) {
	if attrs == nil {
		return "", false
	}
	for _, key := range keys {
		v, ok := lookupAttr(attrs, key)
		if !ok || v == nil {
			continue
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s, true
		}
	}
	return "", false
}

// FuelLevelPct extracts a tank fill percentage from Traccar / vendor attributes (IPC W7).
// Prefer explicit % keys; then fuel / io89 / io90 only when value ∈ [0, 100].
// First matching key wins; out-of-range values are ignored (no fall-through).
func FuelLevelPct(attrs map[string]any) *float64 {
	if attrs == nil {
		return nil
	}
	prefer := []string{"fuelLevel", "fuel_level", "fuel_level_pct", "fuelPercent", "fuel_pct"}
	for _, key := range prefer {
		if f, ok := AttrFloat(attrs, key); ok {
			if f >= 0 && f <= 100 {
				return &f
			}
			return nil
		}
	}
	for _, key := range []string{"fuel", "io89", "io90"} {
		if f, ok := AttrFloat(attrs, key); ok {
			if f >= 0 && f <= 100 {
				return &f
			}
			return nil
		}
	}
	return nil
}

// EnrichFromAttributes extracts city / odometer / fuel from position attributes.
func EnrichFromAttributes(attrs map[string]any) (city *string, odo *float64, fuel *float64) {
	if s, ok := AttrString(attrs, "city", "address.city"); ok {
		city = &s
	}
	if f, ok := AttrFloat(attrs, "odometer", "odo", "totalDistance"); ok {
		odo = &f
	}
	fuel = FuelLevelPct(attrs)
	return city, odo, fuel
}

func lookupAttr(attrs map[string]any, key string) (any, bool) {
	if v, ok := attrs[key]; ok {
		return v, true
	}
	parts := strings.Split(key, ".")
	if len(parts) < 2 {
		return nil, false
	}
	cur := any(attrs)
	for _, p := range parts {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok := m[p]
		if !ok {
			return nil, false
		}
		cur = v
	}
	return cur, true
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case int32:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
