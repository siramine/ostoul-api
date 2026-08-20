package driversafety

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// Scored alert types (IPC W4 / D5).
const (
	AlertOverspeed    = "overspeed"
	AlertHarshBraking = "harsh_braking"
	AlertIdleTimeout  = "idle_timeout"
)

// Coaching statuses.
const (
	StatusOpen         = "open"
	StatusAcknowledged = "acknowledged"
	StatusDone         = "done"
	StatusDismissed    = "dismissed"
)

// CoachingScoreThreshold auto-opens coaching when daily score is below this.
const CoachingScoreThreshold = 70

// FormulaID is the locked W4 score formula identifier (COMP-07 explanations).
const FormulaID = "start_100_minus_weighted_caps"

// Components are per-day counters + total deduction used to derive score.
type Components struct {
	Overspeed    int `json:"overspeed"`
	HarshBraking int `json:"harshBraking"`
	IdleTimeout  int `json:"idleTimeout"`
	Deduction    int `json:"deduction"`
}

// ScoreExplanationLine is one scored alert type's contribution to the daily deduction.
type ScoreExplanationLine struct {
	Type   string  `json:"type"`
	Count  int     `json:"count"`
	Cap    int     `json:"cap"`
	Weight float64 `json:"weight"`
	Points float64 `json:"points"`
}

// ScoreExplanation documents how a score was derived (reports / coaching UI).
type ScoreExplanation struct {
	Formula           string                 `json:"formula"`
	CoachingThreshold int                    `json:"coachingThreshold"`
	Weights           map[string]float64     `json:"weights"`
	Caps              map[string]int         `json:"caps"`
	Lines             []ScoreExplanationLine `json:"lines"`
	TotalDeduction    int                    `json:"totalDeduction"`
	Score             *int                   `json:"score"`
	Narrative         string                 `json:"narrative"`
}

// DailyScore is one UTC calendar day of safety scoring for a driver.
type DailyScore struct {
	DriverID          string            `json:"driverId"`
	Date              string            `json:"date"` // YYYY-MM-DD
	Score             *int              `json:"score"`
	Components        Components        `json:"components"`
	UpdatedAt         string            `json:"updatedAt,omitempty"`
	OpenCoachingCount int               `json:"openCoachingCount,omitempty"`
	Explanation       *ScoreExplanation `json:"explanation,omitempty"`
}

// HistoryItem is a compact history row.
type HistoryItem struct {
	Date       string     `json:"date"`
	Score      int        `json:"score"`
	Components Components `json:"components"`
}

// CoachingItem is a coaching queue row.
type CoachingItem struct {
	ID        string      `json:"id"`
	DriverID  string      `json:"driverId"`
	AlertID   string      `json:"alertId,omitempty"`
	Status    string      `json:"status"`
	ScoreDate string      `json:"scoreDate,omitempty"`
	Notes     string      `json:"notes"`
	CreatedAt string      `json:"createdAt"`
	UpdatedAt string      `json:"updatedAt"`
	SLA       CoachingSLA `json:"sla"`
}

// CreateCoachingInput creates a manual coaching item.
// driverId is required unless alertId is set (then driver is resolved from the alert).
type CreateCoachingInput struct {
	DriverID string `json:"driverId"`
	AlertID  string `json:"alertId"`
	Notes    string `json:"notes"`
}

// PatchCoachingInput updates status and/or notes.
type PatchCoachingInput struct {
	Status *string `json:"status"`
	Notes  *string `json:"notes"`
}

// CoachingFilter lists coaching items.
type CoachingFilter struct {
	DriverID string
	Status   string
	SLA      string // ok|due_soon|breached (optional)
	Params   paging.Params
}

// ScoreBands buckets today's scored drivers.
type ScoreBands struct {
	Excellent int `json:"excellent"` // 90–100
	Good      int `json:"good"`      // 70–89
	Fair      int `json:"fair"`      // 50–69
	Poor      int `json:"poor"`      // 0–49
}

// DriverScoreBrief is a compact fleet-dashboard row.
type DriverScoreBrief struct {
	DriverID string `json:"driverId"`
	Name     string `json:"name,omitempty"`
	Score    int    `json:"score"`
	Date     string `json:"date"`
}

// FleetCoachingSummary rolls up coaching queue + SLA.
type FleetCoachingSummary struct {
	Open                int `json:"open"`
	Acknowledged        int `json:"acknowledged"`
	Done                int `json:"done"`
	Dismissed           int `json:"dismissed"`
	SlaBreached         int `json:"slaBreached"`
	SlaDueSoon          int `json:"slaDueSoon"`
	AcknowledgeSLAHours int `json:"acknowledgeSlaHours"`
	CompleteSLAHours    int `json:"completeSlaHours"`
}

// FleetSummary is the fleet-wide safety dashboard rollup (COMP-07).
type FleetSummary struct {
	Date           string               `json:"date"`
	DriversScored  int                  `json:"driversScored"`
	DriversActive  int                  `json:"driversActive"`
	AverageScore   *float64             `json:"averageScore"`
	MedianScore    *int                 `json:"medianScore"`
	BelowThreshold int                  `json:"belowThreshold"`
	Bands          ScoreBands           `json:"bands"`
	Components     Components           `json:"components"`
	Coaching       FleetCoachingSummary `json:"coaching"`
	LowestScores   []DriverScoreBrief   `json:"lowestScores"`
	Explanation    ScoreExplanation     `json:"explanation"`
	UpdatedAt      string               `json:"updatedAt,omitempty"`
}

// Service is the driver safety application boundary.
type Service interface {
	GetSafety(ctx context.Context, tenantID, driverID string) (DailyScore, error)
	History(ctx context.Context, tenantID, driverID string, from, to time.Time) ([]HistoryItem, error)
	ListCoaching(ctx context.Context, tenantID string, f CoachingFilter) (paging.Result[CoachingItem], error)
	CreateCoaching(ctx context.Context, tenantID string, in CreateCoachingInput) (CoachingItem, error)
	PatchCoaching(ctx context.Context, tenantID, id string, in PatchCoachingInput) (CoachingItem, error)
	FleetSummary(ctx context.Context, tenantID string) (FleetSummary, error)
}

// IsScoredAlertType reports whether alert type contributes to the daily score.
func IsScoredAlertType(t string) bool {
	switch strings.TrimSpace(t) {
	case AlertOverspeed, AlertHarshBraking, AlertIdleTimeout:
		return true
	default:
		return false
	}
}

// ComputeScore applies locked W4 weights/caps (D5 + Q4).
// overspeed 40% cap 5, harsh 40% cap 5, idle 20% cap 10.
func ComputeScore(overspeed, harsh, idle int) (score int, c Components) {
	if overspeed < 0 {
		overspeed = 0
	}
	if harsh < 0 {
		harsh = 0
	}
	if idle < 0 {
		idle = 0
	}
	c.Overspeed = overspeed
	c.HarshBraking = harsh
	c.IdleTimeout = idle

	osDed := 0.40 * float64(min(overspeed, 5)) / 5.0 * 100.0
	harshDed := 0.40 * float64(min(harsh, 5)) / 5.0 * 100.0
	idleDed := 0.20 * float64(min(idle, 10)) / 10.0 * 100.0
	deduction := osDed + harshDed + idleDed
	c.Deduction = int(math.Round(deduction))
	score = int(math.Round(100.0 - deduction))
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score, c
}

// ExplainScore builds a report-ready explanation for the given counters.
func ExplainScore(overspeed, harsh, idle int) ScoreExplanation {
	score, c := ComputeScore(overspeed, harsh, idle)
	osPts := 0.40 * float64(min(overspeed, 5)) / 5.0 * 100.0
	harshPts := 0.40 * float64(min(harsh, 5)) / 5.0 * 100.0
	idlePts := 0.20 * float64(min(idle, 10)) / 10.0 * 100.0
	sc := score
	return ScoreExplanation{
		Formula:           FormulaID,
		CoachingThreshold: CoachingScoreThreshold,
		Weights: map[string]float64{
			AlertOverspeed:    0.40,
			AlertHarshBraking: 0.40,
			AlertIdleTimeout:  0.20,
		},
		Caps: map[string]int{
			AlertOverspeed:    5,
			AlertHarshBraking: 5,
			AlertIdleTimeout:  10,
		},
		Lines: []ScoreExplanationLine{
			{Type: AlertOverspeed, Count: c.Overspeed, Cap: 5, Weight: 0.40, Points: round1(osPts)},
			{Type: AlertHarshBraking, Count: c.HarshBraking, Cap: 5, Weight: 0.40, Points: round1(harshPts)},
			{Type: AlertIdleTimeout, Count: c.IdleTimeout, Cap: 10, Weight: 0.20, Points: round1(idlePts)},
		},
		TotalDeduction: c.Deduction,
		Score:          &sc,
		Narrative:      scoreNarrative(sc, c),
	}
}

// FormulaExplanation returns the static formula card (no driver counters).
func FormulaExplanation() ScoreExplanation {
	exp := ExplainScore(0, 0, 0)
	exp.Score = nil
	exp.TotalDeduction = 0
	exp.Narrative = "Daily score starts at 100. Overspeed and harsh braking each contribute up to 40 points of deduction (capped at 5 events); idle timeout contributes up to 20 points (capped at 10). Coaching opens automatically below 70."
	return exp
}

func scoreNarrative(score int, c Components) string {
	if c.Deduction == 0 {
		return "No scored safety events today — score remains 100."
	}
	parts := make([]string, 0, 3)
	if c.Overspeed > 0 {
		parts = append(parts, "overspeed")
	}
	if c.HarshBraking > 0 {
		parts = append(parts, "harsh braking")
	}
	if c.IdleTimeout > 0 {
		parts = append(parts, "idle timeout")
	}
	return "Score " + itoa(score) + " after " + itoa(c.Deduction) + " deduction points from " + strings.Join(parts, ", ") + "."
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// ValidCoachingStatus reports whether status is allowed.
func ValidCoachingStatus(s string) bool {
	switch s {
	case StatusOpen, StatusAcknowledged, StatusDone, StatusDismissed:
		return true
	default:
		return false
	}
}

// NormalizeCreateCoaching validates create input.
// Either driverId or alertId must be present (alertId alone resolves the driver).
func NormalizeCreateCoaching(in CreateCoachingInput) (CreateCoachingInput, error) {
	in.DriverID = strings.TrimSpace(in.DriverID)
	in.AlertID = strings.TrimSpace(in.AlertID)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.DriverID == "" && in.AlertID == "" {
		return CreateCoachingInput{}, apperr.Validation("driverId or alertId is required", apperr.FieldIssue{Field: "driverId", Issue: "required"})
	}
	return in, nil
}

// NormalizePatchCoaching validates patch input.
func NormalizePatchCoaching(in PatchCoachingInput) (PatchCoachingInput, error) {
	if in.Status == nil && in.Notes == nil {
		return PatchCoachingInput{}, apperr.Validation("status or notes required", apperr.FieldIssue{Field: "status", Issue: "required"})
	}
	if in.Status != nil {
		s := strings.TrimSpace(*in.Status)
		if !ValidCoachingStatus(s) {
			return PatchCoachingInput{}, apperr.Validation("invalid status", apperr.FieldIssue{Field: "status", Issue: "invalid"})
		}
		in.Status = &s
	}
	if in.Notes != nil {
		n := strings.TrimSpace(*in.Notes)
		in.Notes = &n
	}
	return in, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
