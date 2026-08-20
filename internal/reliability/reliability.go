package reliability

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Summary is tenant fleet health counts (customer-safe; no platform internals).
type Summary struct {
	TotalVehicles      int `json:"totalVehicles"`
	Online             int `json:"online"`
	Stale              int `json:"stale"`
	Offline            int `json:"offline"`
	WithDevice         int `json:"withDevice"`
	WithoutDevice      int `json:"withoutDevice"`
	StaleOrOffline     int `json:"staleOrOffline"`
	OpenSupportTickets int `json:"openSupportTickets,omitempty"`
}

// VehicleHealth is one vehicle's reliability row.
type VehicleHealth struct {
	VehicleID       string     `json:"vehicleId"`
	Plate           string     `json:"plate"`
	Presence        string     `json:"presence"`
	Motion          string     `json:"motion"`
	Status          string     `json:"status"`
	DeviceID        string     `json:"deviceId,omitempty"`
	DeviceState     string     `json:"deviceState,omitempty"`
	Firmware        string     `json:"firmware,omitempty"`
	LastMessageAt   *time.Time `json:"lastMessageAt,omitempty"`
	LastPositionAt  *time.Time `json:"lastPositionAt,omitempty"`
	LastOnlineAt    *time.Time `json:"lastOnlineAt,omitempty"`
	UpdatedAt       *time.Time `json:"updatedAt,omitempty"`
	Ignition        *bool      `json:"ignition,omitempty"`
	ExtPower        *bool      `json:"extPower,omitempty"`
	BatteryPct      *float64   `json:"batteryPct,omitempty"`
	GsmSignal       *float64   `json:"gsmSignal,omitempty"`
	Satellites      *int       `json:"satellites,omitempty"`
	GpsAccuracyM    *float64   `json:"gpsAccuracyM,omitempty"`
	DiagUpdatedAt   *time.Time `json:"diagUpdatedAt,omitempty"`
	ActiveFaultCodes []string  `json:"activeFaultCodes,omitempty"`
	Lat             *float64   `json:"lat,omitempty"`
	Lng             *float64   `json:"lng,omitempty"`
	Recommendations []string   `json:"recommendations"`
}

// ListFilter narrows vehicle health lists.
type ListFilter struct {
	Presence  string // online|stale|offline (effective presence)
	Query     string
	VehicleID string
	paging.Params
}

// DiagnosticEvent is a material device diagnostic transition.
type DiagnosticEvent struct {
	ID      string         `json:"id"`
	At      time.Time      `json:"at"`
	Kind    string         `json:"kind"`
	Summary string         `json:"summary"`
	Attrs   map[string]any `json:"attrs,omitempty"`
}

type VehicleTimeline struct {
	Vehicle VehicleHealth     `json:"vehicle"`
	Events  []DiagnosticEvent `json:"events"`
}

// TimelineFilter narrows diagnostic event lists.
type TimelineFilter struct {
	Limit int // default 50, max 200
}

// Service is the reliability application boundary.
type Service interface {
	Summary(ctx context.Context, tenantID string) (Summary, error)
	ListVehicles(ctx context.Context, tenantID string, f ListFilter) (paging.Result[VehicleHealth], error)
	VehicleTimeline(ctx context.Context, tenantID, vehicleID string, f TimelineFilter) (VehicleTimeline, error)
}

// RecommendationCodes returns actionable, stable UI codes for a health row.
func RecommendationCodes(v VehicleHealth) []string {
	out := make([]string, 0, 3)
	if v.DeviceID == "" {
		return append(out, "stale_device")
	}
	if v.Presence == string(vehicles.PresenceStale) || v.Presence == string(vehicles.PresenceOffline) {
		out = append(out, "stale_device")
	}
	if v.ExtPower != nil && !*v.ExtPower {
		out = append(out, "check_power")
	}
	if v.GsmSignal != nil && *v.GsmSignal <= 0 {
		out = append(out, "await_signal")
	}
	return out
}

// EffectivePresence maps stored presence + freshness to online|stale|offline.
// Matches overview/analytics read-time stale evaluation.
func EffectivePresence(presence string, updatedAt time.Time, staleAfterSec float64, now time.Time) string {
	switch presence {
	case string(vehicles.PresenceOffline):
		return string(vehicles.PresenceOffline)
	case string(vehicles.PresenceStale):
		return string(vehicles.PresenceStale)
	case string(vehicles.PresenceOnline):
		after := time.Duration(staleAfterSec * float64(time.Second))
		if after <= 0 {
			after = vehicles.DefaultStaleAfter
		}
		if updatedAt.IsZero() || !updatedAt.Add(after).After(now) {
			return string(vehicles.PresenceStale)
		}
		return string(vehicles.PresenceOnline)
	default:
		if presence == "" {
			return string(vehicles.PresenceOffline)
		}
		return presence
	}
}
