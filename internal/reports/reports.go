package reports

import (
	"context"
	"time"
)

const (
	CadenceDaily  = "daily"
	CadenceWeekly = "weekly"
	StatusQueued  = "queued"
	StatusRunning = "running"
	StatusReady   = "ready"
	StatusFailed  = "failed"
)

// Schedule is a recurring executive report.
type Schedule struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenantId"`
	Name       string     `json:"name"`
	Cadence    string     `json:"cadence"`
	Timezone   string     `json:"timezone"`
	DayOfWeek  int        `json:"dayOfWeek"`
	HourLocal  int        `json:"hourLocal"`
	Locale     string     `json:"locale"`
	Recipients []string   `json:"recipients"`
	IncludePDF bool       `json:"includePdf"`
	Active     bool       `json:"active"`
	CreatedBy  string     `json:"createdBy,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastRunAt  *time.Time `json:"lastRunAt,omitempty"`
	NextRunAt  time.Time  `json:"nextRunAt"`
}

// CreateScheduleInput creates a schedule.
type CreateScheduleInput struct {
	Name       string   `json:"name"`
	Cadence    string   `json:"cadence"`
	Timezone   string   `json:"timezone"`
	DayOfWeek  int      `json:"dayOfWeek"`
	HourLocal  int      `json:"hourLocal"`
	Locale     string   `json:"locale"`
	Recipients []string `json:"recipients"`
	IncludePDF bool     `json:"includePdf"`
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
	MaintenanceDue   int
	OpenAlerts       int
	ActionSummary    []string
}

// Service manages schedules and runs.
type Service interface {
	CreateSchedule(ctx context.Context, tenantID, actor string, in CreateScheduleInput) (Schedule, error)
	ListSchedules(ctx context.Context, tenantID string) ([]Schedule, error)
	DeleteSchedule(ctx context.Context, tenantID, id string) error
	ListRuns(ctx context.Context, tenantID string, limit int) ([]Run, error)
	GetRunHTML(ctx context.Context, tenantID, runID string) (subject, html string, err error)
	Preview(ctx context.Context, tenantID, locale string) (subject, html string, err error)
	RunDue(ctx context.Context, now time.Time) (int, error)
	RunNow(ctx context.Context, tenantID, scheduleID string) (Run, error)
}
