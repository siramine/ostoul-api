package telemetry

import (
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// LatLng is a WGS84 point.
type LatLng struct {
	Lat float64
	Lng float64
}

// Mission steers a vehicle toward scripted stops (set by HTTP packs via Engine.SetMission).
type Mission struct {
	Waypoints     []LatLng
	DwellSec      int  // seconds to idle at each waypoint (waste verify ≥45)
	Excursion     bool // force cold-chain excursion while on mission
	ForceOffline  bool
	WaypointIdx   int
	DwellingUntil time.Time
}

// Device is one OsmAnd emitter.
type Device struct {
	OstoulDeviceID  string
	VehicleID       string
	Plate           string
	Profile         string
	IMEI            string
	Serial          string
	TraccarDeviceID string
	Lat             float64
	Lng             float64
	SpeedKmh        float64
	Heading         float64
	AltitudeM       float64
	Ignition        bool
	BatteryPct      float64
	OdometerKm      float64
	FuelPct         float64
	Sat             int
	PosSeq          int64
	Vertical        string

	ColdChain   bool
	TempTarget  float64
	TempC       float64
	HumidityPct float64
	DoorOpen    bool
	DoorUntil   time.Time
	Excursion   bool
	EngineHours float64
	HasEngineH  bool
	// FaultCodes are emitted as OsmAnd `dtcs` for COMP-08 ingest demos (empty = omit).
	FaultCodes []string

	route          *routePath
	routeFailUntil time.Time

	mu      sync.Mutex
	mission *Mission
}

// SetMission replaces the active mission for this device (nil clears).
func (d *Device) SetMission(m *Mission) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if m == nil {
		d.mission = nil
		d.route = nil
		return
	}
	cp := *m
	d.mission = &cp
	d.route = nil
	d.Profile = "moving"
}

func (d *Device) snapshotMission() *Mission {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mission == nil {
		return nil
	}
	cp := *d.mission
	return &cp
}

func (d *Device) updateMission(fn func(m *Mission)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mission == nil {
		return
	}
	fn(d.mission)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func destination(lat, lng, bearingDeg, distKm float64) (float64, float64) {
	const r = 6371.0
	br := bearingDeg * math.Pi / 180
	lat1 := lat * math.Pi / 180
	lng1 := lng * math.Pi / 180
	ang := distKm / r
	lat2 := math.Asin(math.Sin(lat1)*math.Cos(ang) + math.Cos(lat1)*math.Sin(ang)*math.Cos(br))
	lng2 := lng1 + math.Atan2(math.Sin(br)*math.Sin(ang)*math.Cos(lat1),
		math.Cos(ang)-math.Sin(lat1)*math.Sin(lat2))
	return lat2 * 180 / math.Pi, lng2 * 180 / math.Pi
}

func fnv32(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func seedSimProfile(vehicleID, deviceID, status string) string {
	st := strings.ToLower(strings.TrimSpace(status))
	switch st {
	case "maintenance", "critical":
		return st
	}
	profiles := map[string]string{
		"seed_veh_1":  "moving",      // dispatch
		"seed_veh_2":  "moving",      // cold-chain chilled
		"seed_veh_3":  "idling",      // construction
		"seed_veh_4":  "moving",      // field service
		"seed_veh_5":  "offline",     // rental + chaos offline
		"seed_veh_6":  "maintenance", // OOS DVIR
		"seed_veh_7":  "moving",      // waste route B
		"seed_veh_8":  "moving",      // cold-chain frozen
		"seed_veh_9":  "moving",      // school morning
		"seed_veh_10": "moving",      // school afternoon
		"seed_veh_11": "moving",      // waste route A
	}
	if p, ok := profiles[vehicleID]; ok {
		return p
	}
	if strings.HasPrefix(deviceID, "seed_dev_") {
		n := strings.TrimPrefix(deviceID, "seed_dev_")
		if p, ok := profiles["seed_veh_"+n]; ok {
			return p
		}
	}
	return loadMixProfile(vehicleID)
}

func loadMixProfile(vehicleID string) string {
	h := fnv32(vehicleID)
	switch h % 100 {
	case 0, 1, 2, 3, 4:
		return "parked"
	case 5, 6:
		return "idling"
	case 7:
		return "offline"
	default:
		return "moving"
	}
}

func seedHasEngineHours(vehicleID string) bool {
	switch vehicleID {
	case "seed_veh_3", "seed_veh_5", "seed_veh_6", "seed_veh_8":
		return true
	default:
		return false
	}
}

// seedFaultCodes returns stable demo DTCs for COMP-08 live OsmAnd ingest (mirrors simfixture).
func seedFaultCodes(vehicleID string) []string {
	switch vehicleID {
	case "seed_veh_1":
		return []string{"P0300", "P0420"}
	case "seed_veh_2":
		return []string{"P0128"}
	case "seed_veh_3":
		return []string{"U0100"}
	case "seed_veh_4":
		return []string{"ENGINE_OVERHEAT"}
	case "seed_veh_6":
		return []string{"C0035"}
	case "seed_veh_11":
		return []string{"B0001"}
	default:
		return nil
	}
}

func applyColdChainSim(d *Device, tempAttr, humAttr *float64) {
	d.ColdChain = true
	switch d.VehicleID {
	case "seed_veh_8":
		d.TempTarget = -17.5
	default:
		d.TempTarget = 4.0
	}
	if tempAttr != nil {
		d.TempC = *tempAttr
	} else {
		d.TempC = d.TempTarget
	}
	if humAttr != nil {
		d.HumidityPct = *humAttr
	} else if d.TempTarget < 0 {
		d.HumidityPct = 38
	} else {
		d.HumidityPct = 62
	}
	d.DoorOpen = false
}

func advanceColdChain(d *Device, now time.Time, forceExcursion bool) {
	if !d.ColdChain {
		return
	}
	if d.DoorOpen && now.After(d.DoorUntil) {
		d.DoorOpen = false
	}
	if !d.DoorOpen && rand.Float64() < 0.02 {
		d.DoorOpen = true
		d.DoorUntil = now.Add(time.Duration(20+rand.Intn(40)) * time.Second)
	}
	if forceExcursion {
		d.Excursion = true
	} else if !d.Excursion && rand.Float64() < 0.015 {
		d.Excursion = true
	} else if d.Excursion && rand.Float64() < 0.08 {
		d.Excursion = false
	}

	target := d.TempTarget
	if d.DoorOpen {
		if target < 0 {
			target += 4
		} else {
			target += 3
		}
	}
	if d.Excursion {
		if target < 0 {
			target = -12
		} else {
			target = 11
		}
	}
	d.TempC += (target - d.TempC) * 0.25
	d.TempC += (rand.Float64() - 0.5) * 0.15
	d.HumidityPct = clamp(d.HumidityPct+(rand.Float64()-0.5)*1.2, 15, 90)
}
