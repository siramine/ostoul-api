package fuelanalytics

import (
	"math"
	"sort"
	"time"
)

// Fraud / spend exception statuses (COMP-09).
const (
	FraudStatusOpen     = "open"
	FraudStatusResolved = "resolved"
)

// Fraud risk levels (deterministic; no ML).
const (
	FraudRiskCritical = "critical"
	FraudRiskHigh     = "high"
	FraudRiskMedium   = "medium"
	FraudRiskLow      = "low"
)

// Exception flag codes.
const (
	FlagUnmatched           = "unmatched"
	FlagVolumeMismatch      = "volume_mismatch"
	FlagLowTelematicsMatch  = "low_telematics_match"
	FlagOutsideHours        = "outside_hours"
	FlagOutsideGeofence     = "outside_geofence"
	FlagOdometerJump        = "odometer_jump"
	FlagOverLiterCap        = "over_liter_cap"
	FlagNoFillEvent         = "no_fill_event"
)

// DefaultLowMatchThreshold: scores below this raise low_telematics_match.
const DefaultLowMatchThreshold = 70

// DefaultSpendPolicy returns COMP-09 v1 defaults (always-allowed hours, no geo cap).
func DefaultSpendPolicy(tenantID string) SpendPolicy {
	return SpendPolicy{
		TenantID:           tenantID,
		AllowedHoursStart:  0,
		AllowedHoursEnd:    24,
		AllowedGeofenceIDs: []string{},
		MaxOdometerJumpKm:  2000,
		VolumeMismatchPct:  DefaultVolumeMismatchPct,
		MaxLitersPerTxn:    0,
		UpdatedAt:          time.Time{},
	}
}

// SpendPolicy is tenant card-auth / spend heuristics (not issuer network auth).
type SpendPolicy struct {
	TenantID           string    `json:"tenantId"`
	AllowedHoursStart  int       `json:"allowedHoursStart"`
	AllowedHoursEnd    int       `json:"allowedHoursEnd"`
	AllowedGeofenceIDs []string  `json:"allowedGeofenceIds"`
	MaxOdometerJumpKm  float64   `json:"maxOdometerJumpKm"`
	VolumeMismatchPct  float64   `json:"volumeMismatchPct"`
	MaxLitersPerTxn    float64   `json:"maxLitersPerTxn"`
	UpdatedAt          time.Time `json:"updatedAt,omitempty"`
}

// FraudException is one imported transaction in the fraud exception queue.
type FraudException struct {
	TransactionID          string    `json:"transactionId"`
	ImportID               string    `json:"importId,omitempty"`
	VehicleID              string    `json:"vehicleId"`
	Plate                  string    `json:"plate"`
	LoggedAt               time.Time `json:"loggedAt"`
	Liters                 float64   `json:"liters"`
	CostMad                float64   `json:"costMad"`
	Odometer               float64   `json:"odometer,omitempty"`
	Station                string    `json:"station,omitempty"`
	CardNumber             string    `json:"cardNumber,omitempty"`
	ReconciliationStatus   string    `json:"reconciliationStatus"`
	MatchedFillEventID     string    `json:"matchedFillEventId,omitempty"`
	TelematicsMatchScore   int       `json:"telematicsMatchScore"`
	Risk                   string    `json:"risk"`
	Flags                  []string  `json:"flags"`
	FraudStatus            string    `json:"fraudStatus"`
	FraudResolveNote       string    `json:"fraudResolveNote,omitempty"`
	FillDetectedAt         *time.Time `json:"fillDetectedAt,omitempty"`
	FillEstLiters          float64   `json:"fillEstLiters,omitempty"`
	FillLat                float64   `json:"fillLat,omitempty"`
	FillLng                float64   `json:"fillLng,omitempty"`
}

// FraudSummary rolls up open exceptions for dashboard strips.
type FraudSummary struct {
	OpenTotal   int            `json:"openTotal"`
	OpenCostMad float64        `json:"openCostMad"`
	ByRisk      map[string]int `json:"byRisk"`
	ByFlag      map[string]int `json:"byFlag"`
}

// FraudExceptionsResult is GET /fuel/fraud/exceptions.
type FraudExceptionsResult struct {
	Summary FraudSummary     `json:"summary"`
	Items   []FraudException `json:"items"`
}

// ListFraudOpts filters the exception queue.
type ListFraudOpts struct {
	VehicleID string
	Risk      string
	Status    string // open|resolved|any (default open)
	Limit     int
}

// TelematicsMatchInput feeds ScoreTelematicsMatch.
type TelematicsMatchInput struct {
	ReconciliationStatus string
	Liters               float64
	LoggedAt             time.Time
	HasFill              bool
	FillDetectedAt       time.Time
	FillEstLiters        float64
	FillLinked           bool
}

// ScoreTelematicsMatch returns 0–100 how well a card txn matches telematics.
func ScoreTelematicsMatch(in TelematicsMatchInput) int {
	score := 45
	if in.FillLinked || (in.HasFill && in.ReconciliationStatus == TransactionStatusMatched) {
		score += 25
	}
	if in.HasFill {
		delta := math.Abs(in.LoggedAt.Sub(in.FillDetectedAt).Hours())
		switch {
		case delta <= 0.25:
			score += 20
		case delta <= 1:
			score += 14
		case delta <= 2:
			score += 8
		case delta <= 4:
			score += 2
		default:
			score -= 10
		}
		if in.FillEstLiters > 0 && in.Liters > 0 {
			diffPct := math.Abs(in.Liters-in.FillEstLiters) / in.Liters * 100
			switch {
			case diffPct <= 15:
				score += 15
			case diffPct <= 30:
				score += 5
			default:
				score -= 20
			}
		}
	} else {
		score -= 20
	}
	switch in.ReconciliationStatus {
	case TransactionStatusUnmatched:
		score -= 15
	case TransactionStatusVolumeMismatch:
		score -= 20
	case TransactionStatusMatched:
		score += 5
	case TransactionStatusDismissed:
		score += 0
	}
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

// EvaluateFraudFlags applies spend-policy heuristics + score onto a candidate.
type FraudEvalContext struct {
	Policy            SpendPolicy
	Score             int
	ReconStatus       string
	LoggedAt          time.Time
	Liters            float64
	Odometer          float64
	PriorOdometer     float64
	HasPriorOdometer  bool
	Lat               float64
	Lng               float64
	HasLocation       bool
	InsideAllowedGeo  bool // true when policy has no geo list OR point inside one
	VolumeMismatchPct float64 // observed vs fill; 0 if unknown
	HasVolumeCompare  bool
}

// EvaluateFraudFlags returns sorted unique flags for an exception candidate.
func EvaluateFraudFlags(ctx FraudEvalContext) []string {
	flags := make([]string, 0, 6)
	add := func(f string) {
		for _, x := range flags {
			if x == f {
				return
			}
		}
		flags = append(flags, f)
	}

	if ctx.ReconStatus == TransactionStatusUnmatched {
		add(FlagUnmatched)
	}
	if ctx.ReconStatus == TransactionStatusVolumeMismatch {
		add(FlagVolumeMismatch)
	}
	if ctx.Score < DefaultLowMatchThreshold {
		add(FlagLowTelematicsMatch)
	}
	if !ctx.HasLocation && ctx.ReconStatus != TransactionStatusMatched {
		// scored path already covers no fill; keep explicit when useful for UI
		if ctx.Score < DefaultLowMatchThreshold {
			add(FlagNoFillEvent)
		}
	}

	p := ctx.Policy
	if p.AllowedHoursEnd > p.AllowedHoursStart {
		h := ctx.LoggedAt.UTC().Hour()
		if h < p.AllowedHoursStart || h >= p.AllowedHoursEnd {
			add(FlagOutsideHours)
		}
	} else if p.AllowedHoursEnd < p.AllowedHoursStart {
		// overnight window e.g. 22–6
		h := ctx.LoggedAt.UTC().Hour()
		if h < p.AllowedHoursStart && h >= p.AllowedHoursEnd {
			add(FlagOutsideHours)
		}
	}

	if len(p.AllowedGeofenceIDs) > 0 {
		if !ctx.HasLocation || !ctx.InsideAllowedGeo {
			add(FlagOutsideGeofence)
		}
	}

	if p.MaxOdometerJumpKm > 0 && ctx.HasPriorOdometer && ctx.Odometer > 0 && ctx.PriorOdometer > 0 {
		jump := ctx.Odometer - ctx.PriorOdometer
		if jump > p.MaxOdometerJumpKm {
			add(FlagOdometerJump)
		}
	}

	volPct := p.VolumeMismatchPct
	if volPct <= 0 {
		volPct = DefaultVolumeMismatchPct
	}
	if ctx.HasVolumeCompare && ctx.VolumeMismatchPct > volPct {
		add(FlagVolumeMismatch)
	}

	if p.MaxLitersPerTxn > 0 && ctx.Liters > p.MaxLitersPerTxn {
		add(FlagOverLiterCap)
	}

	sort.Strings(flags)
	return flags
}

// RiskFromFlags picks the highest risk implied by flags.
func RiskFromFlags(flags []string, score int) string {
	has := func(f string) bool {
		for _, x := range flags {
			if x == f {
				return true
			}
		}
		return false
	}
	switch {
	case has(FlagOutsideGeofence) && (has(FlagLowTelematicsMatch) || has(FlagUnmatched)):
		return FraudRiskCritical
	case has(FlagOdometerJump) && has(FlagOverLiterCap):
		return FraudRiskCritical
	case has(FlagOutsideGeofence), has(FlagOdometerJump), has(FlagOverLiterCap):
		return FraudRiskHigh
	case has(FlagVolumeMismatch), has(FlagUnmatched) && score < 50:
		return FraudRiskHigh
	case has(FlagOutsideHours), has(FlagUnmatched), has(FlagLowTelematicsMatch):
		return FraudRiskMedium
	case len(flags) > 0:
		return FraudRiskLow
	case score < DefaultLowMatchThreshold:
		return FraudRiskMedium
	default:
		return FraudRiskLow
	}
}

// IsOpenFraudCandidate reports whether an open txn should appear in the queue.
func IsOpenFraudCandidate(fraudStatus, reconStatus string, score int, flags []string) bool {
	if fraudStatus != "" && fraudStatus != FraudStatusOpen {
		return false
	}
	if reconStatus == TransactionStatusDismissed {
		return false
	}
	if len(flags) > 0 {
		return true
	}
	if reconStatus == TransactionStatusUnmatched || reconStatus == TransactionStatusVolumeMismatch {
		return true
	}
	return score < DefaultLowMatchThreshold
}
