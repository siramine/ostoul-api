package catalog

import "github.com/ostoul/ostoul-api/pkg/apperr"

// AllowedAlertRuleTypes is the IPC W8/W7 MVP catalog (fuel_sudden_drop evaluated since W7).
var AllowedAlertRuleTypes = map[string]bool{
	"overspeed":        true,
	"idle_timeout":     true,
	"harsh_braking":    true,
	"offline":          true,
	"geofence_enter":   true,
	"geofence_exit":    true,
	"battery_low":      true,
	"ext_power_lost":   true,
	"fuel_sudden_drop": true,
}

// ValidateAlertRuleType rejects unknown rule types.
func ValidateAlertRuleType(ruleType string) error {
	if ruleType == "" {
		return nil // repo defaults empty → overspeed
	}
	if !AllowedAlertRuleTypes[ruleType] {
		return apperr.Validation("invalid ruleType", apperr.FieldIssue{Field: "ruleType", Issue: "invalid"})
	}
	return nil
}

// DefaultAlertRuleThreshold returns a sensible default when threshold is zero.
func DefaultAlertRuleThreshold(ruleType string, threshold float64) float64 {
	if threshold != 0 {
		return threshold
	}
	switch ruleType {
	case "", "overspeed":
		return 120
	case "idle_timeout":
		return 15
	case "harsh_braking":
		return 30
	case "battery_low":
		return 20
	case "fuel_sudden_drop":
		return 15
	default:
		return 0
	}
}
