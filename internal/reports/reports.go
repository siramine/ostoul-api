package reports

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const (
	CadenceDaily  = "daily"
	CadenceWeekly = "weekly"
	CadenceMonthly = "monthly"
	StatusQueued  = "queued"
	StatusRunning = "running"
	StatusReady   = "ready"
	StatusFailed  = "failed"
)

const (
	TemplateExecutive        = "executive"
	TemplateMaintenanceMonth = "maintenance_monthly"
)

// Recipient is one email destination with optional per-recipient prefs.
type Recipient struct {
	Email      string `json:"email"`
	Locale     string `json:"locale,omitempty"`     // en|fr|ar; empty → schedule.locale
	IncludePDF bool   `json:"includePdf,omitempty"` // default applied in normalize from schedule
}

// EffectiveLocale returns the recipient override or the schedule default.
func (r Recipient) EffectiveLocale(scheduleLocale string) string {
	loc := strings.ToLower(strings.TrimSpace(r.Locale))
	if loc == "fr" || loc == "en" || loc == "ar" {
		return loc
	}
	switch scheduleLocale {
	case "fr", "ar":
		return scheduleLocale
	default:
		return "en"
	}
}

// RecipientList unmarshals legacy string arrays and object arrays.
type RecipientList []Recipient

// UnmarshalJSON accepts ["a@x.com"] and [{email,locale,includePdf}].
func (l *RecipientList) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*l = nil
		return nil
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(data, &raws); err != nil {
		return err
	}
	out := make([]Recipient, 0, len(raws))
	for _, raw := range raws {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, Recipient{Email: s})
			}
			continue
		}
		var r Recipient
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		out = append(out, r)
	}
	*l = out
	return nil
}

// ParseRecipientsJSON reads recipients JSONB that may contain strings or objects.
func ParseRecipientsJSON(raw []byte) RecipientList {
	if len(raw) == 0 || string(raw) == "null" {
		return RecipientList{}
	}
	var list RecipientList
	if err := json.Unmarshal(raw, &list); err != nil {
		return RecipientList{}
	}
	if list == nil {
		return RecipientList{}
	}
	return list
}

// Schedule is a recurring executive report.
type Schedule struct {
	ID         string        `json:"id"`
	TenantID   string        `json:"tenantId"`
	Template   string        `json:"template"`
	Name       string        `json:"name"`
	Cadence    string        `json:"cadence"`
	Timezone   string        `json:"timezone"`
	DayOfWeek  int           `json:"dayOfWeek"`
	HourLocal  int           `json:"hourLocal"`
	Locale     string        `json:"locale"`
	Recipients RecipientList `json:"recipients"`
	IncludePDF bool          `json:"includePdf"`
	Active     bool          `json:"active"`
	CreatedBy  string        `json:"createdBy,omitempty"`
	CreatedAt  time.Time     `json:"createdAt"`
	LastRunAt  *time.Time    `json:"lastRunAt,omitempty"`
	NextRunAt  time.Time     `json:"nextRunAt"`
}

// CreateScheduleInput creates a schedule.
type CreateScheduleInput struct {
	Template   string        `json:"template"`
	Name       string        `json:"name"`
	Cadence    string        `json:"cadence"`
	Timezone   string        `json:"timezone"`
	DayOfWeek  int           `json:"dayOfWeek"`
	HourLocal  int           `json:"hourLocal"`
	Locale     string        `json:"locale"`
	Recipients RecipientList `json:"recipients"`
	IncludePDF bool          `json:"includePdf"`
}

// Run is one generated report execution.
type Run struct {
	ID          string     `json:"id"`
	ScheduleID  string     `json:"scheduleId"`
	TenantID    string     `json:"tenantId"`
	Status      string     `json:"status"`
	PeriodStart *time.Time `json:"periodStart,omitempty"`
	PeriodEnd   *time.Time `json:"periodEnd,omitempty"`
	Subject     string     `json:"subject,omitempty"`
	Error       string     `json:"error,omitempty"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// Snapshot is assembled KPI content for a period.
type Snapshot struct {
	TenantName       string
	ReportHeader     string
	ReportFooter     string
	LogoURL          string
	PeriodStart      time.Time
	PeriodEnd        time.Time
	DistanceKm       float64
	ActiveVehicles   int
	InactiveVehicles int
	StaleOrOffline   int
	LateJobs         int
	CompletedJobs    int
	FuelLiters       float64
	FuelCostMAD      float64
	IdleLiters       float64
	IdleCostMAD      float64
	IdleHours        float64
	FuelAnomalies    int
	MaintenanceDue   int
	OpenAlerts       int
	ActionSummary    []string
}

type MaintenanceMonthlyItem struct {
	Month          string  `json:"month"`
	PartsMAD       float64 `json:"partsMad"`
	LabourMAD      float64 `json:"labourMad"`
	TotalMAD       float64 `json:"totalMad"`
	WorkOrderCount int     `json:"workOrderCount"`
}

// PreviewRequest renders a report snapshot without creating a run.
type PreviewRequest struct {
	Locale   string
	Cadence  string
	Template string
	From     time.Time // optional; zero uses cadence window
	To       time.Time
}

// Service manages schedules and runs.
type Service interface {
	CreateSchedule(ctx context.Context, tenantID, actor string, in CreateScheduleInput) (Schedule, error)
	ListSchedules(ctx context.Context, tenantID string) ([]Schedule, error)
	DeleteSchedule(ctx context.Context, tenantID, id string) error
	ListRuns(ctx context.Context, tenantID string, limit int) ([]Run, error)
	GetRunHTML(ctx context.Context, tenantID, runID string) (subject, html string, err error)
	Preview(ctx context.Context, tenantID string, req PreviewRequest) (subject, html string, err error)
	RunDue(ctx context.Context, now time.Time) (int, error)
	RunNow(ctx context.Context, tenantID, scheduleID string) (Run, error)
	HubSummary(ctx context.Context, tenantID string, from, to time.Time, opts HubSummaryOpts) (HubSummary, error)
}
