package dispatch

import (
	"context"
	"time"
)

// Job status machine.
const (
	StatusDraft      = "draft"
	StatusUnassigned = "unassigned"
	StatusAssigned   = "assigned"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusCancelled  = "cancelled"
	StatusFailed     = "failed"
)

const (
	StopPending   = "pending"
	StopEnRoute   = "en_route"
	StopArrived   = "arrived"
	StopCompleted = "completed"
	StopSkipped   = "skipped"
	StopFailed    = "failed"
)

const (
	StopPickup   = "pickup"
	StopDelivery = "delivery"
	StopWaypoint = "waypoint"
)

// Job is a dispatch work unit.
type Job struct {
	ID                   string     `json:"id"`
	TenantID             string     `json:"tenantId"`
	Reference            string     `json:"reference"`
	CustomerName         string     `json:"customerName"`
	Priority             string     `json:"priority"`
	Status               string     `json:"status"`
	VehicleID            string     `json:"vehicleId,omitempty"`
	DriverID             string     `json:"driverId,omitempty"`
	AssetID              string     `json:"assetId,omitempty"`
	BranchID             string     `json:"branchId,omitempty"`
	TemplateID           string     `json:"templateId,omitempty"`
	RequiredPayloadKg    float64    `json:"requiredPayloadKg,omitempty"`
	RequiredLicenseClass string     `json:"requiredLicenseClass,omitempty"`
	FailureReasonCode    string     `json:"failureReasonCode,omitempty"`
	QuotedRevenue        float64    `json:"quotedRevenue,omitempty"` // COMP-10 optional revenue for margin hint
	ScheduledStart       *time.Time `json:"scheduledStart,omitempty"`
	ScheduledEnd         *time.Time `json:"scheduledEnd,omitempty"`
	Notes                string     `json:"notes,omitempty"`
	CreatedBy            string     `json:"createdBy,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt"`
	Stops                []Stop     `json:"stops,omitempty"`
	VehiclePlate         string     `json:"vehiclePlate,omitempty"`
	DriverName           string     `json:"driverName,omitempty"`
}

// Stop is an ordered stop on a job.
type Stop struct {
	ID              string     `json:"id"`
	TenantID        string     `json:"tenantId"`
	JobID           string     `json:"jobId"`
	Seq             int        `json:"seq"`
	Kind            string     `json:"kind"`
	SiteID          string     `json:"siteId,omitempty"`
	Address         string     `json:"address"`
	Lat             float64    `json:"lat"`
	Lng             float64    `json:"lng"`
	WindowStart     *time.Time `json:"windowStart,omitempty"`
	WindowEnd       *time.Time `json:"windowEnd,omitempty"`
	Status          string     `json:"status"`
	EtaAt           *time.Time `json:"etaAt,omitempty"`
	ArrivedAt       *time.Time `json:"arrivedAt,omitempty"`
	CompletedAt     *time.Time `json:"completedAt,omitempty"`
	GeofenceID      string     `json:"geofenceId,omitempty"`
	LateNotified    bool       `json:"lateNotified,omitempty"`
	ArriveSuggested bool       `json:"arriveSuggested,omitempty"`
	POD             *POD       `json:"pod,omitempty"`
}

// Event is an append-only job timeline entry.
type Event struct {
	ID       string         `json:"id"`
	TenantID string         `json:"tenantId"`
	JobID    string         `json:"jobId"`
	StopID   string         `json:"stopId,omitempty"`
	Type     string         `json:"type"`
	ActorID  string         `json:"actorId,omitempty"`
	Payload  map[string]any `json:"payload,omitempty"`
	At       time.Time      `json:"at"`
}

// POD is proof of delivery evidence.
type POD struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	JobID        string    `json:"jobId"`
	StopID       string    `json:"stopId"`
	SignedBy     string    `json:"signedBy"`
	Notes        string    `json:"notes,omitempty"`
	PhotoKey     string    `json:"-"`
	SignatureKey string    `json:"-"`
	PhotoURL     string    `json:"photoUrl,omitempty"`
	SignatureURL string    `json:"signatureUrl,omitempty"`
	Lat          float64   `json:"lat,omitempty"`
	Lng          float64   `json:"lng,omitempty"`
	CapturedAt   time.Time `json:"capturedAt"`
	CapturedBy   string    `json:"capturedBy,omitempty"`
}

// CreateJobInput creates a job (optionally with stops).
type CreateJobInput struct {
	Reference            string
	CustomerName         string
	Priority             string
	Notes                string
	VehicleID            string
	DriverID             string
	AssetID              string
	BranchID             string
	TemplateID           string
	RequiredPayloadKg    float64
	RequiredLicenseClass string
	QuotedRevenue        float64
	ScheduledStart       *time.Time
	ScheduledEnd         *time.Time
	CreatedBy            string
	Stops                []StopInput
}

// StopInput is used when creating/updating stops.
type StopInput struct {
	ID          string
	Seq         int
	Kind        string
	SiteID      string
	Address     string
	Lat         float64
	Lng         float64
	WindowStart *time.Time
	WindowEnd   *time.Time
	GeofenceID  string
}

// UpdateJobInput patches job fields.
type UpdateJobInput struct {
	Reference      *string
	CustomerName   *string
	Priority       *string
	Notes          *string
	AssetID        *string
	QuotedRevenue  *float64
	ScheduledStart *time.Time
	ScheduledEnd   *time.Time
}

// Blocker explains why assign is refused or warned.
type Blocker struct {
	Code            string `json:"code"`
	Message         string `json:"message"`
	Severity        string `json:"severity"` // block | warn
	VehicleID       string `json:"vehicleId,omitempty"`
	DriverID        string `json:"driverId,omitempty"`
	WorkOrderID     string `json:"workOrderId,omitempty"`
	WorkOrderStatus string `json:"workOrderStatus,omitempty"`
	WorkOrderDue    string `json:"workOrderDue,omitempty"`
	DVIRID          string `json:"dvirId,omitempty"`
}

// ExceptionItem is one row on the ops exception board.
type ExceptionItem struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	JobID      string `json:"jobId,omitempty"`
	StopID     string `json:"stopId,omitempty"`
	VehicleID  string `json:"vehicleId,omitempty"`
	DriverID   string `json:"driverId,omitempty"`
	AlertID    string `json:"alertId,omitempty"`
	OccurredAt string `json:"occurredAt,omitempty"`
}

// DVIRTemplate is a pre-trip checklist template.
type DVIRTemplate struct {
	ID       string   `json:"id"`
	TenantID string   `json:"tenantId"`
	Name     string   `json:"name"`
	Items    []string `json:"items"`
	Active   bool     `json:"active"`
}

// DVIRDefect is a reported defect on a submission.
type DVIRDefect struct {
	ID       string `json:"id"`
	Item     string `json:"item"`
	Severity string `json:"severity"`
	Notes    string `json:"notes,omitempty"`
}

// DVIRSubmission is a completed inspection.
type DVIRSubmission struct {
	ID             string       `json:"id"`
	TenantID       string       `json:"tenantId"`
	VehicleID      string       `json:"vehicleId"`
	DriverID       string       `json:"driverId,omitempty"`
	TemplateID     string       `json:"templateId,omitempty"`
	Status         string       `json:"status"`
	Notes          string       `json:"notes,omitempty"`
	BlocksDispatch bool         `json:"blocksDispatch"`
	SubmittedAt    time.Time    `json:"submittedAt"`
	Defects        []DVIRDefect `json:"defects,omitempty"`
}

// FuelLog captures a refill.
type FuelLog struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	VehicleID    string    `json:"vehicleId"`
	VehiclePlate string    `json:"vehiclePlate,omitempty"`
	JobID        string    `json:"jobId,omitempty"`
	Liters       float64   `json:"liters"`
	CostMAD      float64   `json:"costMad"`
	Odometer     float64   `json:"odometer"`
	ReceiptKey   string    `json:"-"`
	ReceiptURL   string    `json:"receiptUrl,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	LoggedBy     string    `json:"loggedBy,omitempty"`
	LoggedAt     time.Time `json:"loggedAt"`
	// Variance vs recent trip fuelUsedL when known.
	VarianceL   *float64 `json:"varianceL,omitempty"`
	VarianceTip string   `json:"varianceTip,omitempty"`
}

// DriverShift is a light roster window.
type DriverShift struct {
	ID       string    `json:"id"`
	TenantID string    `json:"tenantId"`
	DriverID string    `json:"driverId"`
	StartAt  time.Time `json:"startAt"`
	EndAt    time.Time `json:"endAt"`
	Status   string    `json:"status"`
	Notes    string    `json:"notes,omitempty"`
}

// ListFilter filters jobs.
type ListFilter struct {
	Status    string
	DriverID  string
	VehicleID string
	BranchID  string
	// BranchIDs when non-nil scopes list for non-Admin members.
	BranchIDs *[]string
	From      *time.Time
	To        *time.Time
	Limit     int
	Offset    int
}

// Default detour policy (R6). Alert is off until explicitly enabled per tenant.
const (
	DefaultDetourCorridorRadiusM = 300
	DefaultDetourMinMinutes      = 5
)

// TenantSettings holds dispatch policy (detour alert opt-in + COMP-10 cost basis).
type TenantSettings struct {
	TenantID              string    `json:"tenantId"`
	DetourAlertEnabled    bool      `json:"detourAlertEnabled"`
	DetourCorridorRadiusM int       `json:"detourCorridorRadiusM"`
	DetourMinMinutes      int       `json:"detourMinMinutes"`
	RouteCostPerKm        float64   `json:"routeCostPerKm"` // COMP-10; 0 = profitability cost unavailable
	UpdatedAt             time.Time `json:"updatedAt"`
}

// PatchSettingsInput updates dispatch tenant settings (nil = leave unchanged).
type PatchSettingsInput struct {
	DetourAlertEnabled    *bool    `json:"detourAlertEnabled"`
	DetourCorridorRadiusM *int     `json:"detourCorridorRadiusM"`
	DetourMinMinutes      *int     `json:"detourMinMinutes"`
	RouteCostPerKm        *float64 `json:"routeCostPerKm"`
}

// DefaultSettings returns opt-in-off detour defaults for a tenant with no row.
func DefaultSettings(tenantID string) TenantSettings {
	return TenantSettings{
		TenantID:              tenantID,
		DetourAlertEnabled:    false,
		DetourCorridorRadiusM: DefaultDetourCorridorRadiusM,
		DetourMinMinutes:      DefaultDetourMinMinutes,
		RouteCostPerKm:        0,
		UpdatedAt:             time.Now().UTC(),
	}
}

// CanTransition reports whether from→to is allowed.
func CanTransition(from, to string) bool {
	if from == to {
		return true
	}
	allowed := map[string][]string{
		StatusDraft:      {StatusUnassigned, StatusCancelled},
		StatusUnassigned: {StatusAssigned, StatusCancelled},
		StatusAssigned:   {StatusInProgress, StatusCancelled, StatusUnassigned},
		StatusInProgress: {StatusCompleted, StatusFailed},
	}
	for _, t := range allowed[from] {
		if t == to {
			return true
		}
	}
	return false
}

// HasBlockingGate reports whether any gate blocker has severity "block".
// Warn-level blockers (e.g. outside_shift) do not prevent assign.
func HasBlockingGate(blockers []Blocker) bool {
	for _, b := range blockers {
		if b.Severity == "block" {
			return true
		}
	}
	return false
}

// Service is the dispatch application boundary.
type Service interface {
	ListJobs(ctx context.Context, tenantID string, f ListFilter) ([]Job, int, error)
	ListJobsForDriver(ctx context.Context, tenantID, driverID string) ([]Job, error)
	GetJob(ctx context.Context, tenantID, id string) (Job, error)
	CreateJob(ctx context.Context, tenantID string, in CreateJobInput) (Job, error)
	UpdateJob(ctx context.Context, tenantID, id string, in UpdateJobInput) (Job, error)
	AssignJob(ctx context.Context, tenantID, jobID, vehicleID, driverID, actorID string) (Job, []Blocker, error)
	SetJobStatus(ctx context.Context, tenantID, jobID, status, reason, actorID string) (Job, error)
	SetJobStatusWithFailure(ctx context.Context, tenantID, jobID, status, reason, failureReasonCode, actorID string) (Job, error)
	Timeline(ctx context.Context, tenantID, jobID string) ([]Event, error)

	AddStop(ctx context.Context, tenantID, jobID string, in StopInput) (Stop, error)
	UpdateStop(ctx context.Context, tenantID, jobID, stopID string, in StopInput) (Stop, error)
	DeleteStop(ctx context.Context, tenantID, jobID, stopID string) error
	ReorderStops(ctx context.Context, tenantID, jobID string, stopIDs []string) error
	ArriveStop(ctx context.Context, tenantID, jobID, stopID, actorID string) (Stop, error)
	CompleteStop(ctx context.Context, tenantID, jobID, stopID, actorID string) (Stop, error)
	SkipStop(ctx context.Context, tenantID, jobID, stopID, actorID string) (Stop, error)
	SubmitPOD(ctx context.Context, tenantID string, pod POD) (POD, error)
	GetPOD(ctx context.Context, tenantID, podID string) (POD, error)

	CanAssign(ctx context.Context, tenantID, vehicleID, driverID string) ([]Blocker, error)
	// VehiclePayloadCapacity returns vehicles.payload_capacity_kg (0 when unknown/missing).
	VehiclePayloadCapacity(ctx context.Context, tenantID, vehicleID string) (float64, error)
	ListExceptions(ctx context.Context, tenantID string, day time.Time) ([]ExceptionItem, error)

	ListDVIRTemplates(ctx context.Context, tenantID string) ([]DVIRTemplate, error)
	SubmitDVIR(ctx context.Context, tenantID string, sub DVIRSubmission) (DVIRSubmission, error)
	ListDVIRForVehicle(ctx context.Context, tenantID, vehicleID string, limit int) ([]DVIRSubmission, error)

	CreateFuelLog(ctx context.Context, tenantID string, log FuelLog) (FuelLog, error)
	ListFuelLogs(ctx context.Context, tenantID, vehicleID string, limit int) ([]FuelLog, error)
	GetFuelLog(ctx context.Context, tenantID, id string) (FuelLog, error)

	HitchAsset(ctx context.Context, tenantID, vehicleID, assetID string) error
	UnhitchAsset(ctx context.Context, tenantID, vehicleID string) error

	CreateShift(ctx context.Context, tenantID string, s DriverShift) (DriverShift, error)
	ListShifts(ctx context.Context, tenantID, driverID string) ([]DriverShift, error)

	// ETA worker helpers
	ActiveJobsByVehicle(ctx context.Context, tenantID, vehicleID string) ([]Job, error)
	UpdateStopETA(ctx context.Context, tenantID, stopID string, eta time.Time) error
	MarkStopLate(ctx context.Context, tenantID, jobID, stopID string) error
	SuggestArrive(ctx context.Context, tenantID, jobID, stopID string) error
	DriverIDForUser(ctx context.Context, userID string) (string, error)

	// Detour policy (R6; default disabled)
	GetSettings(ctx context.Context, tenantID string) (TenantSettings, error)
	PatchSettings(ctx context.Context, tenantID string, in PatchSettingsInput) (TenantSettings, error)
}

// Assignment is retained for backward compatibility with the old placeholder.
type Assignment struct {
	ID        string
	TenantID  string
	VehicleID string
	DriverID  string
	Status    string
}
