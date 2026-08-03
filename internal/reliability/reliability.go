package reliability

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Summary is tenant fleet health counts (customer-safe; no platform internals).
type Summary struct {
	TotalVehicles  int `json:"totalVehicles"`
	Online         int `json:"online"`
	Stale          int `json:"stale"`
	Offline        int `json:"offline"`
	WithDevice     int `json:"withDevice"`
	WithoutDevice  int `json:"withoutDevice"`
	StaleOrOffline int `json:"staleOrOffline"`
}

// VehicleHealth is one vehicle's reliability row.
type VehicleHealth struct {
	VehicleID      string     `json:"vehicleId"`
	Plate          string     `json:"plate"`
	Presence       string     `json:"presence"`
	Motion         string     `json:"motion"`
	Status         string     `json:"status"`
	DeviceID       string     `json:"deviceId,omitempty"`
	DeviceState    string     `json:"deviceState,omitempty"`
	Firmware       string     `json:"firmware,omitempty"`
	LastMessageAt  *time.Time `json:"lastMessageAt,omitempty"`
	LastPositionAt *time.Time `json:"lastPositionAt,omitempty"`
	LastOnlineAt   *time.Time `json:"lastOnlineAt,omitempty"`
	UpdatedAt      *time.Time `json:"updatedAt,omitempty"`
	Ignition       *bool      `json:"ignition,omitempty"`
	ExtPower       *bool      `json:"extPower,omitempty"`
	BatteryPct     *float64   `json:"batteryPct,omitempty"`
	GsmSignal      *float64   `json:"gsmSignal,omitempty"`
	Satellites     *int       `json:"satellites,omitempty"`
	GpsAccuracyM   *float64   `json:"gpsAccuracyM,omitempty"`
	Lat            *float64   `json:"lat,omitempty"`
	Lng            *float64   `json:"lng,omitempty"`
}

// ListFilter narrows vehicle health lists.
type ListFilter struct {
	Presence string // online|stale|offline (effective presence)
	Query    string
	paging.Params
}

// Service is the reliability application boundary.
type Service interface {
	Summary(ctx context.Context, tenantID string) (Summary, error)
	ListVehicles(ctx context.Context, tenantID string, f ListFilter) (paging.Result[VehicleHealth], error)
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
