package dispatchops

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/dispatch"
)

// TemplateStop is a stop blueprint stored on a job template.
type TemplateStop struct {
	Seq     int     `json:"seq"`
	Kind    string  `json:"kind"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	SiteID  string  `json:"siteId,omitempty"`
}

type Template struct {
	ID                    string         `json:"id"`
	TenantID              string         `json:"tenantId"`
	Name                  string         `json:"name"`
	CustomerName          string         `json:"customerName,omitempty"`
	Priority              string         `json:"priority"`
	Notes                 string         `json:"notes,omitempty"`
	BranchID              string         `json:"branchId,omitempty"`
	RequiredPayloadKg     float64        `json:"requiredPayloadKg,omitempty"`
	RequiredLicenseClass  string         `json:"requiredLicenseClass,omitempty"`
	Stops                 []TemplateStop `json:"stops,omitempty"`
	Active                bool           `json:"active"`
	CreatedAt             time.Time      `json:"createdAt"`
	UpdatedAt             time.Time      `json:"updatedAt"`
}

type Schedule struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenantId"`
	TemplateID   string     `json:"templateId"`
	Name         string     `json:"name,omitempty"`
	IntervalDays int        `json:"intervalDays"`
	NextRunAt    time.Time  `json:"nextRunAt"`
	Active       bool       `json:"active"`
	LastRunAt    *time.Time `json:"lastRunAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type FailureReason struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Code      string    `json:"code"`
	Label     string    `json:"label"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type CreateTemplateInput struct {
	Name                 string         `json:"name"`
	CustomerName         string         `json:"customerName"`
	Priority             string         `json:"priority"`
	Notes                string         `json:"notes"`
	BranchID             string         `json:"branchId"`
	RequiredPayloadKg    float64        `json:"requiredPayloadKg"`
	RequiredLicenseClass string         `json:"requiredLicenseClass"`
	Stops                []TemplateStop `json:"stops"`
	Active               *bool          `json:"active"`
}

type PatchTemplateInput struct {
	Name                 *string         `json:"name"`
	CustomerName         *string         `json:"customerName"`
	Priority             *string         `json:"priority"`
	Notes                *string         `json:"notes"`
	BranchID             *string         `json:"branchId"`
	RequiredPayloadKg    *float64        `json:"requiredPayloadKg"`
	RequiredLicenseClass *string         `json:"requiredLicenseClass"`
	Stops                *[]TemplateStop `json:"stops"`
	Active               *bool           `json:"active"`
}

type MaterializeInput struct {
	Reference      string     `json:"reference"`
	VehicleID      string     `json:"vehicleId"`
	DriverID       string     `json:"driverId"`
	ScheduledStart *time.Time `json:"scheduledStart"`
	ScheduledEnd   *time.Time `json:"scheduledEnd"`
	CreatedBy      string     `json:"-"`
}

type CreateScheduleInput struct {
	TemplateID   string     `json:"templateId"`
	Name         string     `json:"name"`
	IntervalDays int        `json:"intervalDays"`
	NextRunAt    *time.Time `json:"nextRunAt"`
	Active       *bool      `json:"active"`
}

type PatchScheduleInput struct {
	Name         *string    `json:"name"`
	IntervalDays *int       `json:"intervalDays"`
	NextRunAt    *time.Time `json:"nextRunAt"`
	Active       *bool      `json:"active"`
}

type CreateFailureReasonInput struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Active *bool  `json:"active"`
}

type PatchFailureReasonInput struct {
	Code   *string `json:"code"`
	Label  *string `json:"label"`
	Active *bool   `json:"active"`
}

type ImportResult struct {
	Created int                 `json:"created"`
	Failed  int                 `json:"failed"`
	Errors  []ImportRowError    `json:"errors,omitempty"`
	Jobs    []dispatch.Job      `json:"jobs,omitempty"`
}

type ImportRowError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// JobCreator is the existing CreateJob path (emits job.created).
type JobCreator interface {
	CreateJob(ctx context.Context, tenantID string, in dispatch.CreateJobInput) (dispatch.Job, error)
}

// Service is dispatch ops (templates, recurring, import, failure catalog).
type Service interface {
	CreateTemplate(ctx context.Context, tenantID string, in CreateTemplateInput) (Template, error)
	GetTemplate(ctx context.Context, tenantID, id string) (Template, error)
	ListTemplates(ctx context.Context, tenantID string) ([]Template, error)
	PatchTemplate(ctx context.Context, tenantID, id string, in PatchTemplateInput) (Template, error)
	DeleteTemplate(ctx context.Context, tenantID, id string) error
	MaterializeTemplate(ctx context.Context, tenantID, templateID string, in MaterializeInput) (dispatch.Job, error)

	CreateSchedule(ctx context.Context, tenantID string, in CreateScheduleInput) (Schedule, error)
	ListSchedules(ctx context.Context, tenantID string) ([]Schedule, error)
	PatchSchedule(ctx context.Context, tenantID, id string, in PatchScheduleInput) (Schedule, error)
	DeleteSchedule(ctx context.Context, tenantID, id string) error
	// RunDueSchedules materializes jobs for due recurring schedules via CreateJob.
	RunDueSchedules(ctx context.Context) (int, error)

	CreateFailureReason(ctx context.Context, tenantID string, in CreateFailureReasonInput) (FailureReason, error)
	ListFailureReasons(ctx context.Context, tenantID string) ([]FailureReason, error)
	PatchFailureReason(ctx context.Context, tenantID, id string, in PatchFailureReasonInput) (FailureReason, error)
	DeleteFailureReason(ctx context.Context, tenantID, id string) error
	ValidateFailureReason(ctx context.Context, tenantID, code string) error

	ImportJobsCSV(ctx context.Context, tenantID, actorID string, rows []map[string]string) (ImportResult, error)
}
