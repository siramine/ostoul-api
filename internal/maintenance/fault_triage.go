package maintenance

import (
	"strings"
	"time"
)

// Risk levels for diagnostic fault triage (deterministic; no ML).
const (
	RiskCritical = "critical"
	RiskHigh     = "high"
	RiskMedium   = "medium"
	RiskLow      = "low"
)

// Fault categories for operator grouping.
const (
	CategoryEngine       = "engine"
	CategoryEmissions    = "emissions"
	CategoryBrakes       = "brakes"
	CategoryElectrical   = "electrical"
	CategoryTransmission = "transmission"
	CategoryNetwork      = "network"
	CategoryBody         = "body"
	CategoryOther        = "other"
)

// RecommendedAction is the suggested work-order shape for a fault code.
type RecommendedAction struct {
	Summary        string `json:"summary"`
	WOType         string `json:"woType"`
	WOPriority     string `json:"woPriority"`
	BlocksDispatch bool   `json:"blocksDispatch"`
}

// FaultTriageItem is one active vehicle fault on the triage board.
type FaultTriageItem struct {
	VehicleID           string            `json:"vehicleId"`
	Vehicle             string            `json:"vehicle"`
	DeviceID            string            `json:"deviceId,omitempty"`
	Code                string            `json:"code"`
	Risk                string            `json:"risk"`
	Category            string            `json:"category"`
	RecommendedAction   RecommendedAction `json:"recommendedAction"`
	FirstSeenAt         *time.Time        `json:"firstSeenAt,omitempty"`
	LastSeenAt          *time.Time        `json:"lastSeenAt,omitempty"`
	EventID             string            `json:"eventId,omitempty"`
	OpenWorkOrderID     string            `json:"openWorkOrderId,omitempty"`
	OpenWorkOrderStatus string            `json:"openWorkOrderStatus,omitempty"`
}

// FaultTriageSummary rolls up active faults for the maintenance board.
type FaultTriageSummary struct {
	Total    int            `json:"total"`
	Unlinked int            `json:"unlinked"`
	ByRisk   map[string]int `json:"byRisk"`
}

// FaultTriageResult is GET /maintenance/fault-triage.
type FaultTriageResult struct {
	Summary FaultTriageSummary `json:"summary"`
	Items   []FaultTriageItem  `json:"items"`
}

// FaultTriageFilter narrows the triage list.
type FaultTriageFilter struct {
	Risk      string // critical|high|medium|low
	Linked    string // open|none|any (default any)
	VehicleID string
	Query     string
}

// CreateFaultWorkOrderInput creates a catalog WO from an active fault.
type CreateFaultWorkOrderInput struct {
	VehicleID string `json:"vehicleId"`
	Code      string `json:"code"`
	EventID   string `json:"eventId"`
	Due       string `json:"due"`
	Assignee  string `json:"assignee"`
	Note      string `json:"note"`
}

// FaultWorkOrderResult is POST /maintenance/fault-triage/work-orders.
type FaultWorkOrderResult struct {
	WorkOrderID string            `json:"workOrderId"`
	Created     bool              `json:"created"`
	WorkOrder   MaterializedWO    `json:"workOrder"`
	Action      RecommendedAction `json:"recommendedAction"`
}

type knownFault struct {
	Risk     string
	Category string
	Summary  string
	Priority string
	Block    bool
}

// knownFaultExact is a small deterministic catalog (COMP-08 Slice B).
var knownFaultExact = map[string]knownFault{
	"P0300": {RiskHigh, CategoryEngine, "Investigate random/multiple misfire", "High", false},
	"P0301": {RiskHigh, CategoryEngine, "Investigate cylinder 1 misfire", "High", false},
	"P0302": {RiskHigh, CategoryEngine, "Investigate cylinder 2 misfire", "High", false},
	"P0303": {RiskHigh, CategoryEngine, "Investigate cylinder 3 misfire", "High", false},
	"P0304": {RiskHigh, CategoryEngine, "Investigate cylinder 4 misfire", "High", false},
	"P0420": {RiskMedium, CategoryEmissions, "Check catalytic converter efficiency", "Medium", false},
	"P0430": {RiskMedium, CategoryEmissions, "Check bank 2 catalyst efficiency", "Medium", false},
	"P0171": {RiskMedium, CategoryEngine, "Diagnose system too lean (bank 1)", "Medium", false},
	"P0174": {RiskMedium, CategoryEngine, "Diagnose system too lean (bank 2)", "Medium", false},
	"P0128": {RiskLow, CategoryEngine, "Check coolant thermostat / temperature", "Low", false},
	"C0035": {RiskHigh, CategoryBrakes, "Inspect ABS wheel speed sensor (LF)", "High", true},
	"C0040": {RiskHigh, CategoryBrakes, "Inspect ABS wheel speed sensor (RF)", "High", true},
	"U0100": {RiskHigh, CategoryNetwork, "Lost communication with ECM/PCM", "High", false},
	"U0101": {RiskHigh, CategoryNetwork, "Lost communication with TCM", "High", false},
	"B0001": {RiskMedium, CategoryBody, "Inspect driver frontal stage 1 deployment control", "Medium", false},
}

// RecommendFault returns risk + recommended WO shape for a normalized code.
func RecommendFault(code string) (risk, category string, action RecommendedAction) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return RiskMedium, CategoryOther, RecommendedAction{
			Summary:    "Investigate unknown diagnostic fault",
			WOType:     "Diagnostic inspection",
			WOPriority: "Medium",
		}
	}
	if k, ok := knownFaultExact[code]; ok {
		return k.Risk, k.Category, RecommendedAction{
			Summary:        k.Summary,
			WOType:         "DTC " + code + " — " + shortLabel(k.Summary),
			WOPriority:     k.Priority,
			BlocksDispatch: k.Block,
		}
	}
	// Keyword / prefix heuristics for unknown codes.
	upper := code
	switch {
	case strings.Contains(upper, "OVERHEAT") || strings.Contains(upper, "COOLANT"):
		return RiskCritical, CategoryEngine, RecommendedAction{
			Summary:        "Critical: coolant / overheat fault — inspect immediately",
			WOType:         "DTC " + code + " — Overheat",
			WOPriority:     "Critical",
			BlocksDispatch: true,
		}
	case strings.Contains(upper, "OIL") && strings.Contains(upper, "PRESS"):
		return RiskCritical, CategoryEngine, RecommendedAction{
			Summary:        "Critical: low oil pressure — stop vehicle",
			WOType:         "DTC " + code + " — Oil pressure",
			WOPriority:     "Critical",
			BlocksDispatch: true,
		}
	case strings.HasPrefix(upper, "P03"): // misfire family
		return RiskHigh, CategoryEngine, RecommendedAction{
			Summary:    "Investigate misfire-related fault " + code,
			WOType:     "DTC " + code + " — Misfire",
			WOPriority: "High",
		}
	case strings.HasPrefix(upper, "C00") || strings.HasPrefix(upper, "C1"):
		return RiskHigh, CategoryBrakes, RecommendedAction{
			Summary:        "Inspect chassis/ABS fault " + code,
			WOType:         "DTC " + code + " — Chassis",
			WOPriority:     "High",
			BlocksDispatch: true,
		}
	case strings.HasPrefix(upper, "U0") || strings.HasPrefix(upper, "U1"):
		return RiskHigh, CategoryNetwork, RecommendedAction{
			Summary:    "Investigate network/communication fault " + code,
			WOType:     "DTC " + code + " — Network",
			WOPriority: "High",
		}
	case strings.HasPrefix(upper, "P04"):
		return RiskMedium, CategoryEmissions, RecommendedAction{
			Summary:    "Check emissions-related fault " + code,
			WOType:     "DTC " + code + " — Emissions",
			WOPriority: "Medium",
		}
	case strings.HasPrefix(upper, "P07") || strings.HasPrefix(upper, "P17"):
		return RiskMedium, CategoryTransmission, RecommendedAction{
			Summary:    "Inspect transmission fault " + code,
			WOType:     "DTC " + code + " — Transmission",
			WOPriority: "Medium",
		}
	case strings.HasPrefix(upper, "B"):
		return RiskLow, CategoryBody, RecommendedAction{
			Summary:    "Inspect body/electrical fault " + code,
			WOType:     "DTC " + code + " — Body",
			WOPriority: "Low",
		}
	case strings.HasPrefix(upper, "P"):
		return RiskMedium, CategoryEngine, RecommendedAction{
			Summary:    "Investigate powertrain fault " + code,
			WOType:     "DTC " + code + " — Powertrain",
			WOPriority: "Medium",
		}
	default:
		return RiskMedium, CategoryOther, RecommendedAction{
			Summary:    "Investigate diagnostic fault " + code,
			WOType:     "DTC " + code,
			WOPriority: "Medium",
		}
	}
}

func shortLabel(summary string) string {
	summary = strings.TrimSpace(summary)
	// Strip leading "Investigate "/"Check "/"Diagnose "/"Inspect "
	for _, p := range []string{"Investigate ", "Check ", "Diagnose ", "Inspect "} {
		if strings.HasPrefix(summary, p) {
			summary = summary[len(p):]
			break
		}
	}
	if len(summary) > 48 {
		return summary[:48]
	}
	return summary
}

// RiskRank orders risks for sorting (lower = more urgent).
func RiskRank(risk string) int {
	switch strings.ToLower(risk) {
	case RiskCritical:
		return 0
	case RiskHigh:
		return 1
	case RiskMedium:
		return 2
	case RiskLow:
		return 3
	default:
		return 4
	}
}
