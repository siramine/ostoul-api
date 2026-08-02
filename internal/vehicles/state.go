package vehicles

import "time"

// Presence is connectivity relative to recent telemetry.
type Presence string

const (
	PresenceOnline  Presence = "online"
	PresenceOffline Presence = "offline"
	PresenceStale   Presence = "stale"
)

// Motion is derived from speed + ignition (maps to moving/idling/parked).
type Motion string

const (
	MotionMoving Motion = "moving"
	MotionIdling Motion = "idling"
	MotionParked Motion = "parked"
)

// DefaultStaleAfter is how long without events before online → stale.
const DefaultStaleAfter = 3 * time.Minute

// MovingSpeedKmh is the speed threshold used by trips and vehicle-state.
const MovingSpeedKmh = 5.0

// CurrentState is the authoritative live snapshot for a vehicle.
type CurrentState struct {
	VehicleID      string
	TenantID       string
	Presence       Presence
	Motion         Motion
	DeviceID       string
	Lat            *float64
	Lng            *float64
	SpeedKmh       float64
	Ignition       *bool
	Heading        float64
	Attributes     map[string]any
	LastEventAt    *time.Time
	LastPositionAt *time.Time
	LastOnlineAt   *time.Time
	StaleAfter     time.Duration
	OverrideStatus Status // maintenance|critical|"" 
	UpdatedAt      time.Time
}

// DeriveMotion maps speed + ignition to motion.
func DeriveMotion(speedKmh float64, ignition *bool) Motion {
	if speedKmh > MovingSpeedKmh {
		return MotionMoving
	}
	ignOn := false
	if ignition != nil {
		ignOn = *ignition
	} else if speedKmh > 0 {
		// No ignition attribute: treat any non-zero slow speed as idling.
		ignOn = true
	}
	if ignOn {
		return MotionIdling
	}
	return MotionParked
}

// EffectiveStatus is what APIs and overview should expose.
// Override (maintenance/critical) wins; offline/stale presence maps to offline;
// otherwise motion.
func EffectiveStatus(presence Presence, motion Motion, override Status) Status {
	if override == StatusMaintenance || override == StatusCritical {
		return override
	}
	if presence == PresenceOffline || presence == PresenceStale {
		return StatusOffline
	}
	switch motion {
	case MotionMoving:
		return StatusMoving
	case MotionIdling:
		return StatusIdling
	case MotionParked:
		return StatusParked
	default:
		return StatusOffline
	}
}

// PresenceAt returns presence including read-time stale (silent past stale_after).
// Freshness uses UpdatedAt (server ingest / last write time). Device fix timestamps
// (LastEventAt / LastPositionAt) can lag under Kafka backlog or clock skew without
// meaning the device has gone silent.
func PresenceAt(st CurrentState, now time.Time) Presence {
	if st.Presence != PresenceOnline {
		return st.Presence
	}
	after := st.StaleAfter
	if after <= 0 {
		after = DefaultStaleAfter
	}
	ref := st.UpdatedAt
	if ref.IsZero() {
		if st.LastEventAt != nil {
			ref = *st.LastEventAt
		} else if st.LastPositionAt != nil {
			ref = *st.LastPositionAt
		} else {
			return PresenceStale
		}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if !ref.Add(after).After(now) {
		return PresenceStale
	}
	return PresenceOnline
}

// EffectiveStatusAt is EffectiveStatus with read-time stale evaluation.
func EffectiveStatusAt(st CurrentState, now time.Time) Status {
	return EffectiveStatus(PresenceAt(st, now), st.Motion, st.OverrideStatus)
}

// IsOverrideStatus reports whether status is a manual ops override.
func IsOverrideStatus(s Status) bool {
	return s == StatusMaintenance || s == StatusCritical
}

// StatusAuto clears a manual override and returns to telemetry-derived status.
const StatusAuto Status = "auto"
