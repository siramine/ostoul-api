// Package dispatchintel is COMP-10 dispatch intelligence helpers for job route reads.
// Free-flow OSRM remains the default; traffic-aware is an explicit unavailable option
// until a commercial provider is chosen (see docs/features/dispatch-intel-v2.md).
package dispatchintel

import (
	"math"
	"strings"
)

// ETA modes for GET /jobs/{id}/route?etaMode=
const (
	EtaModeFreeFlow = "free_flow"
	EtaModeTraffic  = "traffic"
)

// Restriction statuses.
const (
	StatusOK          = "ok"
	StatusWarn        = "warn"
	StatusBlock       = "block"
	StatusUnavailable = "unavailable"
)

// Restriction codes.
const (
	CodeWeight        = "weight"
	CodeTruckProfile  = "truck_profile"
	CodeBridge        = "bridge"
	CodeHazmat        = "hazmat"
)

// Profitability statuses.
const (
	ProfitUnavailable = "unavailable"
	ProfitCostOnly    = "cost_only"
	ProfitMargin      = "margin"
)

// MaxDepotHints caps multi-depot ETA suggestions.
const MaxDepotHints = 5

// NormalizeEtaMode returns free_flow or traffic.
func NormalizeEtaMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case EtaModeTraffic, "live", "traffic_aware":
		return EtaModeTraffic
	default:
		return EtaModeFreeFlow
	}
}

// RouteOptions describes ETA honesty for the route read model.
type RouteOptions struct {
	EtaMode                string `json:"etaMode"`
	TrafficAwareAvailable  bool   `json:"trafficAwareAvailable"`
	TrafficAwareReason     string `json:"trafficAwareReason,omitempty"`
	RoutingProvider        string `json:"routingProvider"` // osrm
	FreeFlowDefault        bool   `json:"freeFlowDefault"`
}

// RestrictionCheck is one truck/weight/bridge (or honest-unavailable) check.
type RestrictionCheck struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // ok | warn | block | unavailable
	Status   string `json:"status"`   // same as severity for clients that key on status
	Message  string `json:"message"`
}

// DepotHint is a free-flow ETA from origin → branch depot.
type DepotHint struct {
	BranchID   string  `json:"branchId"`
	Name       string  `json:"name"`
	Role       string  `json:"role,omitempty"` // home | nearby
	DistanceM  float64 `json:"distanceM"`
	DurationS  float64 `json:"durationS"`
	EtaSource  string  `json:"etaSource"` // osrm | haversine
	FreeFlow   bool    `json:"freeFlow"`
	Lat        float64 `json:"lat,omitempty"`
	Lng        float64 `json:"lng,omitempty"`
}

// ProfitabilityHint is cost / optional margin when data exists.
type ProfitabilityHint struct {
	Status           string  `json:"status"` // unavailable | cost_only | margin
	DistanceKm       float64 `json:"distanceKm,omitempty"`
	EstimatedCost    float64 `json:"estimatedCost,omitempty"`
	QuotedRevenue    float64 `json:"quotedRevenue,omitempty"`
	Margin           float64 `json:"margin,omitempty"`
	Currency         string  `json:"currency,omitempty"`
	Basis            string  `json:"basis,omitempty"` // route_cost_per_km
	UnavailableReason string `json:"unavailableReason,omitempty"`
}

// DefaultRouteOptions locks OSRM free-flow honesty (D1/D2).
func DefaultRouteOptions(etaMode string) RouteOptions {
	mode := NormalizeEtaMode(etaMode)
	opts := RouteOptions{
		EtaMode:               mode,
		TrafficAwareAvailable: false,
		RoutingProvider:       "osrm",
		FreeFlowDefault:       true,
	}
	if mode == EtaModeTraffic {
		opts.TrafficAwareReason = "no_traffic_provider_configured"
	}
	return opts
}

// BuildWeightRestriction compares job required payload vs vehicle capacity.
// Missing capacity with a required payload → warn (cannot verify), not silent ok.
func BuildWeightRestriction(requiredPayloadKg, capacityKg float64) RestrictionCheck {
	if requiredPayloadKg <= 0 {
		return RestrictionCheck{
			Code: CodeWeight, Severity: StatusOK, Status: StatusOK,
			Message: "no_payload_requirement",
		}
	}
	if capacityKg <= 0 {
		return RestrictionCheck{
			Code: CodeWeight, Severity: StatusWarn, Status: StatusWarn,
			Message: "vehicle_capacity_unknown",
		}
	}
	if capacityKg < requiredPayloadKg {
		return RestrictionCheck{
			Code: CodeWeight, Severity: StatusBlock, Status: StatusBlock,
			Message: "payload_exceeds_capacity",
		}
	}
	return RestrictionCheck{
		Code: CodeWeight, Severity: StatusOK, Status: StatusOK,
		Message: "payload_within_capacity",
	}
}

// BuildTruckProfileRestriction notes whether the OSRM profile looks truck-oriented.
func BuildTruckProfileRestriction(profile string) RestrictionCheck {
	p := strings.ToLower(strings.TrimSpace(profile))
	if p == "" {
		return RestrictionCheck{
			Code: CodeTruckProfile, Severity: StatusUnavailable, Status: StatusUnavailable,
			Message: "routing_profile_unknown",
		}
	}
	if strings.Contains(p, "truck") || strings.Contains(p, "hgv") {
		return RestrictionCheck{
			Code: CodeTruckProfile, Severity: StatusOK, Status: StatusOK,
			Message: "truck_profile_active:" + p,
		}
	}
	return RestrictionCheck{
		Code: CodeTruckProfile, Severity: StatusWarn, Status: StatusWarn,
		Message: "car_profile_active:" + p,
	}
}

// BuildBridgeRestriction is honest unavailable (no OSM bridge weight DB wired).
func BuildBridgeRestriction() RestrictionCheck {
	return RestrictionCheck{
		Code: CodeBridge, Severity: StatusUnavailable, Status: StatusUnavailable,
		Message: "bridge_limits_not_configured",
	}
}

// BuildHazmatRestriction is honest unavailable.
func BuildHazmatRestriction() RestrictionCheck {
	return RestrictionCheck{
		Code: CodeHazmat, Severity: StatusUnavailable, Status: StatusUnavailable,
		Message: "hazmat_restrictions_not_configured",
	}
}

// DefaultRestrictions returns Slice A stubs (bridge/hazmat unavailable; weight/truck unknown).
func DefaultRestrictions() []RestrictionCheck {
	return []RestrictionCheck{
		{Code: CodeWeight, Severity: StatusUnavailable, Status: StatusUnavailable, Message: "not_evaluated"},
		{Code: CodeTruckProfile, Severity: StatusUnavailable, Status: StatusUnavailable, Message: "not_evaluated"},
		BuildBridgeRestriction(),
		BuildHazmatRestriction(),
	}
}

// EvaluateRestrictions builds Slice B restriction checks.
func EvaluateRestrictions(requiredPayloadKg, capacityKg float64, routingProfile string, routingEnabled bool) []RestrictionCheck {
	out := make([]RestrictionCheck, 0, 4)
	out = append(out, BuildWeightRestriction(requiredPayloadKg, capacityKg))
	if !routingEnabled {
		out = append(out, RestrictionCheck{
			Code: CodeTruckProfile, Severity: StatusUnavailable, Status: StatusUnavailable,
			Message: "routing_disabled",
		})
	} else {
		out = append(out, BuildTruckProfileRestriction(routingProfile))
	}
	out = append(out, BuildBridgeRestriction(), BuildHazmatRestriction())
	return out
}

// BuildProfitability returns cost / margin hints when data exists.
func BuildProfitability(distanceM, routeCostPerKm, quotedRevenue float64, currency string) ProfitabilityHint {
	if distanceM <= 0 {
		return ProfitabilityHint{
			Status:            ProfitUnavailable,
			UnavailableReason: "no_route_distance",
			Currency:          currency,
		}
	}
	km := distanceM / 1000
	if routeCostPerKm <= 0 {
		return ProfitabilityHint{
			Status:            ProfitUnavailable,
			DistanceKm:        round2(km),
			UnavailableReason: "route_cost_per_km_unset",
			Currency:          currency,
		}
	}
	cost := round2(km * routeCostPerKm)
	hint := ProfitabilityHint{
		Status:        ProfitCostOnly,
		DistanceKm:    round2(km),
		EstimatedCost: cost,
		Currency:      currency,
		Basis:         "route_cost_per_km",
	}
	if quotedRevenue > 0 {
		hint.Status = ProfitMargin
		hint.QuotedRevenue = round2(quotedRevenue)
		hint.Margin = round2(quotedRevenue - cost)
	}
	return hint
}

// StubProfitability is the Slice A empty profitability section.
func StubProfitability() ProfitabilityHint {
	return ProfitabilityHint{
		Status:            ProfitUnavailable,
		UnavailableReason: "not_evaluated",
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// HaversineM returns great-circle distance in meters.
func HaversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const earth = 6371000.0
	toRad := math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLng := (lng2 - lng1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earth * math.Asin(math.Min(1, math.Sqrt(a)))
}
