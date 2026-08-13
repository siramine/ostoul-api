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

// Components are per-day counters + total deduction used to derive score.
type Components struct {
	Overspeed     int `json:"overspeed"`
	HarshBraking  int `json:"harshBraking"`
	IdleTimeout   int `json:"idleTimeout"`
	Deduction     int `json:"deduction"`
}

// DailyScore is one UTC calendar day of safety scoring for a driver.
type DailyScore struct {
	DriverID   string     `json:"driverId"`
	Date       string     `json:"date"` // YYYY-MM-DD
	Score      *int       `json:"score"`
	Components Components `json:"components"`
	UpdatedAt  string     `json:"updatedAt,omitempty"`
	OpenCoachingCount int `json:"openCoachingCount,omitempty"`
}

// HistoryItem is a compact history row.
type HistoryItem struct {
	Date       string     `json:"date"`
	Score      int        `json:"score"`
	Components Components `json:"components"`
}

// CoachingItem is a coaching queue row.
type CoachingItem struct {
	ID        string `json:"id"`
	DriverID  string `json:"driverId"`
	AlertID   string `json:"alertId,omitempty"`
	Status    string `json:"status"`
	ScoreDate string `json:"scoreDate,omitempty"`
	Notes     string `json:"notes"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// CreateCoachingInput creates a manual coaching item.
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
	Params   paging.Params
}

// Service is the driver safety application boundary.
type Service interface {
	GetSafety(ctx context.Context, tenantID, driverID string) (DailyScore, error)
	History(ctx context.Context, tenantID, driverID string, from, to time.Time) ([]HistoryItem, error)
	ListCoaching(ctx context.Context, tenantID string, f CoachingFilter) (paging.Result[CoachingItem], error)
	CreateCoaching(ctx context.Context, tenantID string, in CreateCoachingInput) (CoachingItem, error)
	PatchCoaching(ctx context.Context, tenantID, id string, in PatchCoachingInput) (CoachingItem, error)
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
func NormalizeCreateCoaching(in CreateCoachingInput) (CreateCoachingInput, error) {
	in.DriverID = strings.TrimSpace(in.DriverID)
	in.AlertID = strings.TrimSpace(in.AlertID)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.DriverID == "" {
		return CreateCoachingInput{}, apperr.Validation("driverId is required", apperr.FieldIssue{Field: "driverId", Issue: "required"})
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
