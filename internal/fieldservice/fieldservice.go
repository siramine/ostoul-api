// Package fieldservice is O13 field-service / last-mile (FS1–FS3: presets, board, proof packs, SLA clocks).
package fieldservice

import (
	"context"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/dispatch"
	"github.com/ostoul/ostoul-api/internal/trackinglinks"
)

const (
	SLAEventBreached = "breached"
	SLAEventRescued  = "rescued"

	SLAStateOK       = "ok"
	SLAStateDueSoon  = "due_soon"
	SLAStateBreached = "breached"
	SLAStateRescued  = "rescued"
	SLAStateNone     = "none"
)

// PresetStop is a stop blueprint stored on a field-service preset.
type PresetStop struct {
	Seq     int     `json:"seq"`
	Kind    string  `json:"kind"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	SiteID  string  `json:"siteId,omitempty"`
}

// Preset is an industry pack that seeds jobs + job_ext defaults.
type Preset struct {
	ID                   string       `json:"id"`
	TenantID             string       `json:"tenantId"`
	Name                 string       `json:"name"`
	Industry             string       `json:"industry,omitempty"`
	CustomerName         string       `json:"customerName,omitempty"`
	Priority             string       `json:"priority"`
	Notes                string       `json:"notes,omitempty"`
	BranchID             string       `json:"branchId,omitempty"`
	SLAHours             int          `json:"slaHours"`
	DefaultWindowMinutes int          `json:"defaultWindowMinutes"`
	Stops                []PresetStop `json:"stops,omitempty"`
	Active               bool         `json:"active"`
	CreatedAt            time.Time    `json:"createdAt"`
	UpdatedAt            time.Time    `json:"updatedAt"`
}

// CreatePresetInput creates a preset.
type CreatePresetInput struct {
	Name                 string       `json:"name"`
	Industry             string       `json:"industry"`
	CustomerName         string       `json:"customerName"`
	Priority             string       `json:"priority"`
	Notes                string       `json:"notes"`
	BranchID             string       `json:"branchId"`
	SLAHours             int          `json:"slaHours"`
	DefaultWindowMinutes int          `json:"defaultWindowMinutes"`
	Stops                []PresetStop `json:"stops"`
	Active               *bool        `json:"active"`
}

// PatchPresetInput updates a preset.
type PatchPresetInput struct {
	Name                 *string       `json:"name"`
	Industry             *string       `json:"industry"`
	CustomerName         *string       `json:"customerName"`
	Priority             *string       `json:"priority"`
	Notes                *string       `json:"notes"`
	BranchID             *string       `json:"branchId"`
	SLAHours             *int          `json:"slaHours"`
	DefaultWindowMinutes *int          `json:"defaultWindowMinutes"`
	Stops                *[]PresetStop `json:"stops"`
	Active               *bool         `json:"active"`
}

// JobExt holds vertical fields on a core job (do not fork the job engine).
type JobExt struct {
	JobID              string     `json:"jobId"`
	TenantID           string     `json:"tenantId"`
	PresetID           string     `json:"presetId,omitempty"`
	SLADueAt           *time.Time `json:"slaDueAt,omitempty"`
	CustomerRef        string     `json:"customerRef,omitempty"`
	ServiceWindowStart *time.Time `json:"serviceWindowStart,omitempty"`
	ServiceWindowEnd   *time.Time `json:"serviceWindowEnd,omitempty"`
	Priority           string     `json:"priority"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

// CreateJobInput creates a real dispatch job + field_service_job_ext from a preset.
type CreateJobInput struct {
	PresetID           string     `json:"presetId"`
	Reference          string     `json:"reference"`
	CustomerName       string     `json:"customerName"`
	CustomerRef        string     `json:"customerRef"`
	Priority           string     `json:"priority"`
	Notes              string     `json:"notes"`
	VehicleID          string     `json:"vehicleId"`
	DriverID           string     `json:"driverId"`
	AssetID            string     `json:"assetId"`
	BranchID           string     `json:"branchId"`
	ScheduledStart     *time.Time `json:"scheduledStart"`
	ScheduledEnd       *time.Time `json:"scheduledEnd"`
	SLADueAt           *time.Time `json:"slaDueAt"`
	ServiceWindowStart *time.Time `json:"serviceWindowStart"`
	ServiceWindowEnd   *time.Time `json:"serviceWindowEnd"`
	CreatedBy          string     `json:"-"`
}

// CreatedJob is the vertical create response (core job + ext).
type CreatedJob struct {
	Job dispatch.Job `json:"job"`
	Ext JobExt       `json:"ext"`
}

// BoardItem is one row on the field-service board.
type BoardItem struct {
	JobID              string     `json:"jobId"`
	Reference          string     `json:"reference"`
	CustomerName       string     `json:"customerName,omitempty"`
	Status             string     `json:"status"`
	Priority           string     `json:"priority"`
	BranchID           string     `json:"branchId,omitempty"`
	VehicleID          string     `json:"vehicleId,omitempty"`
	DriverID           string     `json:"driverId,omitempty"`
	ScheduledStart     *time.Time `json:"scheduledStart,omitempty"`
	ScheduledEnd       *time.Time `json:"scheduledEnd,omitempty"`
	PresetID           string     `json:"presetId,omitempty"`
	CustomerRef        string     `json:"customerRef,omitempty"`
	SLADueAt           *time.Time `json:"slaDueAt,omitempty"`
	ServiceWindowStart *time.Time `json:"serviceWindowStart,omitempty"`
	ServiceWindowEnd   *time.Time `json:"serviceWindowEnd,omitempty"`
	// SLAState is ok|due_soon|breached|rescued|none (live clock + durable breach/rescue).
	SLAState string `json:"slaState"`
	// HasPOD is true when at least one POD row exists for the job (FS2 proof packs).
	HasPOD bool `json:"hasPod"`
	// HasSLABreach is true when a durable breached event exists for this job.
	HasSLABreach bool `json:"hasSlaBreach"`
	// HasSLARescue is true when a durable rescued event exists for this job.
	HasSLARescue bool `json:"hasSlaRescue"`
}

// BoardOpts filters the board.
type BoardOpts struct {
	Date     time.Time // UTC day; zero = today UTC
	BranchID string
	SLA      string // optional: ok|due_soon|breached|rescued|none
	Status   string // optional exact job status
	Priority string // optional exact priority
	Limit    int
}

// SLAEvent is a durable breach or rescue row.
type SLAEvent struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenantId"`
	JobID      string     `json:"jobId"`
	Kind       string     `json:"kind"` // breached | rescued
	SLADueAt   *time.Time `json:"slaDueAt,omitempty"`
	AlertID    string     `json:"alertId,omitempty"`
	DedupeKey  string     `json:"dedupeKey"`
	OccurredAt time.Time  `json:"occurredAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// RecordSLAEventInput inserts a breach/rescue once (dedupe_key).
type RecordSLAEventInput struct {
	JobID      string
	Kind       string
	SLADueAt   *time.Time
	AlertID    string
	DedupeKey  string
	OccurredAt time.Time
}

// DueSLABreach is an open field-service job past sla_due_at without a breach event.
type DueSLABreach struct {
	TenantID  string
	JobID     string
	VehicleID string
	Reference string
	Status    string
	SLADueAt  time.Time
}

// DueSLARescue is a completed field-service job with a breach but no rescue yet.
type DueSLARescue struct {
	TenantID    string
	JobID       string
	VehicleID   string
	Reference   string
	Status      string
	SLADueAt    *time.Time
	CompletedAt time.Time
}

// SLAReportOpts scopes the SLA report window.
type SLAReportOpts struct {
	From time.Time
	To   time.Time
}

// SLAReportRow is one job outcome in the SLA report window.
type SLAReportRow struct {
	JobID        string     `json:"jobId"`
	Reference    string     `json:"reference"`
	CustomerName string     `json:"customerName,omitempty"`
	CustomerRef  string     `json:"customerRef,omitempty"`
	Status       string     `json:"status"`
	Priority     string     `json:"priority,omitempty"`
	SLADueAt     *time.Time `json:"slaDueAt,omitempty"`
	// Outcome: on_time | breached | rescued | open_breached | open_ok
	Outcome     string     `json:"outcome"`
	BreachedAt  *time.Time `json:"breachedAt,omitempty"`
	RescuedAt   *time.Time `json:"rescuedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// SLAReport aggregates SLA outcomes for a tenant window.
type SLAReport struct {
	From          time.Time      `json:"from"`
	To            time.Time      `json:"to"`
	JobsWithSLA   int            `json:"jobsWithSla"`
	OnTime        int            `json:"onTime"`
	Breached      int            `json:"breached"`
	Rescued       int            `json:"rescued"`
	OpenBreached  int            `json:"openBreached"`
	OpenOK        int            `json:"openOk"`
	OnTimeRatePct *float64       `json:"onTimeRatePct,omitempty"`
	Items         []SLAReportRow `json:"items"`
}

// PODEvidence is one POD row included in a proof pack.
type PODEvidence struct {
	ID           string    `json:"id"`
	StopID       string    `json:"stopId"`
	SignedBy     string    `json:"signedBy,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	Lat          float64   `json:"lat,omitempty"`
	Lng          float64   `json:"lng,omitempty"`
	CapturedAt   time.Time `json:"capturedAt"`
	CapturedBy   string    `json:"capturedBy,omitempty"`
	HasPhoto     bool      `json:"hasPhoto"`
	HasSignature bool      `json:"hasSignature"`
	PhotoKey     string    `json:"-"`
	SignatureKey string    `json:"-"`
}

// ProofPackMeta is the JSON manifest inside a proof-pack archive.
type ProofPackMeta struct {
	JobID        string        `json:"jobId"`
	Reference    string        `json:"reference,omitempty"`
	CustomerName string        `json:"customerName,omitempty"`
	CustomerRef  string        `json:"customerRef,omitempty"`
	Status       string        `json:"status"`
	Priority     string        `json:"priority,omitempty"`
	TenantName   string        `json:"tenantName,omitempty"`
	ReportHeader string        `json:"reportHeader,omitempty"`
	ReportFooter string        `json:"reportFooter,omitempty"`
	GeneratedAt  time.Time     `json:"generatedAt"`
	PODs         []PODEvidence `json:"pods"`
	// Locale drives PDF label language (en|fr|ar); empty = en.
	Locale string `json:"locale,omitempty"`
	// TemplateID is set when a named template was applied.
	TemplateID string `json:"templateId,omitempty"`
}

// ProofPackTemplate is a named include/locale profile for proof packs (COMP-13).
type ProofPackTemplate struct {
	ID                string    `json:"id"`
	TenantID          string    `json:"tenantId"`
	Name              string    `json:"name"`
	Locale            string    `json:"locale"`
	IsDefault         bool      `json:"isDefault"`
	IncludeBranding   bool      `json:"includeBranding"`
	IncludeCustomer   bool      `json:"includeCustomer"`
	IncludeReference  bool      `json:"includeReference"`
	IncludePriority   bool      `json:"includePriority"`
	IncludePodNotes   bool      `json:"includePodNotes"`
	IncludePodGeo     bool      `json:"includePodGeo"`
	IncludeSummaryPdf bool      `json:"includeSummaryPdf"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// CreateProofPackTemplateInput creates a template.
type CreateProofPackTemplateInput struct {
	Name              string `json:"name"`
	Locale            string `json:"locale"`
	IsDefault         *bool  `json:"isDefault"`
	IncludeBranding   *bool  `json:"includeBranding"`
	IncludeCustomer   *bool  `json:"includeCustomer"`
	IncludeReference  *bool  `json:"includeReference"`
	IncludePriority   *bool  `json:"includePriority"`
	IncludePodNotes   *bool  `json:"includePodNotes"`
	IncludePodGeo     *bool  `json:"includePodGeo"`
	IncludeSummaryPdf *bool  `json:"includeSummaryPdf"`
}

// PatchProofPackTemplateInput updates a template.
type PatchProofPackTemplateInput struct {
	Name              *string `json:"name"`
	Locale            *string `json:"locale"`
	IsDefault         *bool   `json:"isDefault"`
	IncludeBranding   *bool   `json:"includeBranding"`
	IncludeCustomer   *bool   `json:"includeCustomer"`
	IncludeReference  *bool   `json:"includeReference"`
	IncludePriority   *bool   `json:"includePriority"`
	IncludePodNotes   *bool   `json:"includePodNotes"`
	IncludePodGeo     *bool   `json:"includePodGeo"`
	IncludeSummaryPdf *bool   `json:"includeSummaryPdf"`
}

const MaxProofPackTemplates = 20

// LegacyProofPackTemplate returns the pre-COMP-13 hardcoded include set.
func LegacyProofPackTemplate() ProofPackTemplate {
	return ProofPackTemplate{
		Locale:            "en",
		IncludeBranding:   true,
		IncludeCustomer:   true,
		IncludeReference:  true,
		IncludePriority:   true,
		IncludePodNotes:   true,
		IncludePodGeo:     true,
		IncludeSummaryPdf: true,
	}
}

// ProofPack is a downloadable customer-evidence package (ZIP with PDF summary + photos).
type ProofPack struct {
	Filename    string
	ContentType string
	Body        []byte
}

// JobCreator creates core dispatch jobs (implemented by dispatch.Service).
type JobCreator interface {
	CreateJob(ctx context.Context, tenantID string, in dispatch.CreateJobInput) (dispatch.Job, error)
}

// TrackingLinkCreator creates public tracking links (implemented by trackinglinks.Service).
type TrackingLinkCreator interface {
	Create(ctx context.Context, tenantID, jobID, actorID string, in trackinglinks.CreateInput) (trackinglinks.Link, error)
}

// Service is the field-service application boundary (FS1–FS3).
type Service interface {
	ListPresets(ctx context.Context, tenantID string) ([]Preset, error)
	GetPreset(ctx context.Context, tenantID, id string) (Preset, error)
	CreatePreset(ctx context.Context, tenantID string, in CreatePresetInput) (Preset, error)
	PatchPreset(ctx context.Context, tenantID, id string, in PatchPresetInput) (Preset, error)

	CreateJob(ctx context.Context, tenantID string, in CreateJobInput) (CreatedJob, error)
	Board(ctx context.Context, tenantID string, opts BoardOpts) ([]BoardItem, error)

	// GetJobExt returns vertical fields for a field-service job (404 if not in job_ext).
	GetJobExt(ctx context.Context, tenantID, jobID string) (JobExt, error)
	// CreateCustomerTrackingLink applies field-service branded defaults via tracking_links.
	CreateCustomerTrackingLink(ctx context.Context, tenantID, jobID, actorID string, in trackinglinks.CreateInput) (trackinglinks.Link, error)
	// BuildProofPack returns a ZIP (POD metadata + PDF summary + photo/signature blobs).
	// templateID empty uses tenant default template when set, else legacy layout.
	BuildProofPack(ctx context.Context, tenantID, jobID, templateID string) (ProofPack, error)

	ListProofPackTemplates(ctx context.Context, tenantID string) ([]ProofPackTemplate, error)
	GetProofPackTemplate(ctx context.Context, tenantID, id string) (ProofPackTemplate, error)
	CreateProofPackTemplate(ctx context.Context, tenantID string, in CreateProofPackTemplateInput) (ProofPackTemplate, error)
	PatchProofPackTemplate(ctx context.Context, tenantID, id string, in PatchProofPackTemplateInput) (ProofPackTemplate, error)
	DeleteProofPackTemplate(ctx context.Context, tenantID, id string) error

	// SLAReport returns SLA outcomes for jobs with sla_due_at in [from, to).
	SLAReport(ctx context.Context, tenantID string, opts SLAReportOpts) (SLAReport, error)

	// Worker surfaces (cross-tenant poll + durable events).
	ListDueSLABreaches(ctx context.Context, limit int) ([]DueSLABreach, error)
	ListDueSLARescues(ctx context.Context, limit int) ([]DueSLARescue, error)
	RecordSLAEvent(ctx context.Context, tenantID string, in RecordSLAEventInput) (SLAEvent, bool, error)
	SetSLAEventAlertID(ctx context.Context, tenantID, eventID, alertID string) error
	LookupOpenJobForRescue(ctx context.Context, tenantID, jobID string) (DueSLARescue, bool, error)
}

// ComputeSLAState returns board SLA state from live clock + durable breach/rescue.
func ComputeSLAState(status string, due *time.Time, now time.Time, hasBreach, hasRescue bool) string {
	if due == nil && !hasBreach && !hasRescue {
		return SLAStateNone
	}
	st := strings.ToLower(strings.TrimSpace(status))
	done := st == "completed" || st == "cancelled" || st == "failed"
	if hasRescue {
		return SLAStateRescued
	}
	if hasBreach && !done {
		return SLAStateBreached
	}
	if due == nil {
		if hasBreach {
			return SLAStateBreached
		}
		return SLAStateNone
	}
	if !done && now.After(due.UTC()) {
		return SLAStateBreached
	}
	if !done && due.UTC().Sub(now) <= 2*time.Hour {
		return SLAStateDueSoon
	}
	return SLAStateOK
}

// CustomerTrackingDefaults returns share-link defaults for field-service customer ETA.
func CustomerTrackingDefaults(customerRef, reference string) trackinglinks.CreateInput {
	showPOD := true
	showVeh := true
	label := strings.TrimSpace(customerRef)
	if label == "" {
		label = strings.TrimSpace(reference)
	}
	if label != "" {
		label = "Field service · " + label
	} else {
		label = "Field service"
	}
	return trackinglinks.CreateInput{
		VisibilityHours:    trackinglinks.DefaultVisibilityHours,
		LocationPrecisionM: trackinglinks.DefaultPrecisionM,
		ShowPOD:            &showPOD,
		ShowVehicleApprox:  &showVeh,
		Label:              label,
	}
}
