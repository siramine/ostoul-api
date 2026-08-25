package telemetry

// PositionEventAttrAllowlist is the product-used attribute key set for slim
// position.received outbox payloads (TSO S1) and Traccar normalize (S2).
// Keys match extractors in sensors.go, enrich.go, faults.go, and VCS diagnostic mapping.
var PositionEventAttrAllowlist = func() map[string]struct{} {
	keys := []string{
		// Ignition / motion
		"ignition", "ignitionOn", "io1", "motion", "motionState",
		// Fuel
		"fuelLevel", "fuel_level", "fuel_level_pct", "fuelPercent", "fuel_pct", "fuel", "io89", "io90",
		// Temperature / humidity / door
		"temp", "temperature", "tempC", "temp_c", "temp1", "temperature1",
		"humidity", "hum", "humidity_pct", "humidityPercent",
		"door", "doorOpen", "door_open", "io_door",
		// Engine hours
		"engineHours", "engine_hours", "hours", "engineHour", "io449",
		// Battery / ext power / GSM / GPS quality
		"batteryLevel", "battery_pct", "batteryPercent", "battery_level", "io113",
		"ext_power", "external_power", "extPower", "charge",
		"power", "ext_voltage", "externalVoltage", "external_voltage", "io66",
		"gsm_signal", "gsmSignal", "gsm", "signal", "rssi", "io21",
		"satellites", "satellite_count", "sat", "satVisible",
		"gps_accuracy_m", "gps_accuracy", "accuracy",
		// Odometer / address enrichment
		"odometer", "odo", "totalDistance", "city", "address",
		// Fault / DTC
		"dtcs", "dtc", "faultCodes", "fault_codes", "obdDtc", "obd_dtc",
		// School phone GPS / run attribution
		"source", "runId",
	}
	out := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		out[k] = struct{}{}
	}
	return out
}()

// FilterAttributesKeepAllowlisted returns a shallow copy of attrs containing only
// allowlisted keys. Nil/empty input yields nil.
func FilterAttributesKeepAllowlisted(attrs map[string]any) map[string]any {
	kept, _ := FilterAttributesKeepAllowlistedCounted(attrs)
	return kept
}

// FilterAttributesKeepAllowlistedCounted is like FilterAttributesKeepAllowlisted
// but also returns how many keys were dropped (TSO S2 metric).
func FilterAttributesKeepAllowlistedCounted(attrs map[string]any) (kept map[string]any, dropped int) {
	if len(attrs) == 0 {
		return nil, 0
	}
	out := make(map[string]any, len(attrs))
	for k, v := range attrs {
		if _, ok := PositionEventAttrAllowlist[k]; ok {
			out[k] = v
		} else {
			dropped++
		}
	}
	if len(out) == 0 {
		return nil, dropped
	}
	return out, dropped
}
