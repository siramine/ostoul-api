package installations

import (
	"context"
	"strings"
	"time"
)

// Session lifecycle statuses.
const (
	StatusDraft      = "draft"
	StatusInProgress = "in_progress"
	StatusPassed     = "passed"
	StatusFailed     = "failed"
)

// Checklist step ids (fixed order).
const (
	StepIMEI     = "imei"
	StepVehicle  = "vehicle"
	StepAssign   = "assign"
	StepComms    = "comms"
	StepGPS      = "gps"
	StepExtPower = "ext_power"
	StepIgnition = "ignition"
	StepPhotos   = "photos"
	StepNotes    = "notes"
	StepResult   = "result"
)

// Step statuses.
const (
	StepPending = "pending"
	StepPassed  = "passed"
	StepFailed  = "failed"
	StepManual  = "manual" // confirmed without auto signal
)

// GPSFreshness is how recent last_position_at must be for the gps step.
const GPSFreshness = 10 * time.Minute

// ChecklistStep is one install checklist item.
type ChecklistStep struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	Manual      bool       `json:"manual,omitempty"`
	Note        string     `json:"note,omitempty"`
	PhotoKeys   []string   `json:"photoKeys,omitempty"`
}

// SignalSnapshot is live device/vehicle telemetry used by signal steps.
type SignalSnapshot struct {
	Presence       string     `json:"presence,omitempty"`
	DeviceState    string     `json:"deviceState,omitempty"`
	ExtPower       *bool      `json:"extPower,omitempty"`
	Ignition       *bool      `json:"ignition,omitempty"`
	Lat            *float64   `json:"lat,omitempty"`
	Lng            *float64   `json:"lng,omitempty"`
	LastPositionAt *time.Time `json:"lastPositionAt,omitempty"`
	LastMessageAt  *time.Time `json:"lastMessageAt,omitempty"`
	BatteryPct     *float64   `json:"batteryPct,omitempty"`
	GsmSignal      *float64   `json:"gsmSignal,omitempty"`
}

// Session is an installation workflow document.
type Session struct {
	ID               string          `json:"id"`
	TenantID         string          `json:"tenantId"`
	DeviceID         string          `json:"deviceId"`
	VehicleID        string          `json:"vehicleId,omitempty"`
	InstallerUserID  string          `json:"installerUserId,omitempty"`
	Status           string          `json:"status"`
	StartedAt        *time.Time      `json:"startedAt,omitempty"`
	FinishedAt       *time.Time      `json:"finishedAt,omitempty"`
	Lat              *float64        `json:"lat,omitempty"`
	Lng              *float64        `json:"lng,omitempty"`
	Notes            string          `json:"notes,omitempty"`
	ReportKey        string          `json:"reportKey,omitempty"`
	Checklist        []ChecklistStep `json:"checklist"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
	DeviceIMEI       string          `json:"deviceImei,omitempty"`
	VehiclePlate     string          `json:"vehiclePlate,omitempty"`
	Signals          *SignalSnapshot `json:"signals,omitempty"`
	HasReport        bool            `json:"hasReport"`
}

// CreateInput starts a draft session.
type CreateInput struct {
	DeviceID  string `json:"deviceId"`
	VehicleID string `json:"vehicleId,omitempty"`
	Notes     string `json:"notes,omitempty"`
	Lat       *float64 `json:"lat,omitempty"`
	Lng       *float64 `json:"lng,omitempty"`
}

// UpdateStepInput patches one checklist step.
type UpdateStepInput struct {
	Status    string `json:"status,omitempty"` // passed|manual|failed
	Note      string `json:"note,omitempty"`
	VehicleID string `json:"vehicleId,omitempty"` // for vehicle step
	Notes     string `json:"notes,omitempty"`     // session notes (notes step)
}

// CompleteInput finishes the session.
type CompleteInput struct {
	Result string `json:"result"` // passed|failed
	Notes  string `json:"notes,omitempty"`
}

// ListFilter narrows session lists.
type ListFilter struct {
	Status    string
	DeviceID  string
	VehicleID string
	ActiveOnly bool
	Limit     int
}

// Service is the installations application boundary.
type Service interface {
	Create(ctx context.Context, tenantID, actorID string, in CreateInput) (Session, error)
	Get(ctx context.Context, tenantID, id string) (Session, error)
	List(ctx context.Context, tenantID string, f ListFilter) ([]Session, error)
	Start(ctx context.Context, tenantID, id, actorID string) (Session, error)
	UpdateStep(ctx context.Context, tenantID, id, stepID, actorID string, in UpdateStepInput) (Session, error)
	AddPhoto(ctx context.Context, tenantID, id, objectKey string) (Session, error)
	RefreshSignals(ctx context.Context, tenantID, id string) (Session, error)
	Complete(ctx context.Context, tenantID, id, actorID string, in CompleteInput) (Session, error)
	ReportKey(ctx context.Context, tenantID, id string) (string, error)
}

// StepDefs returns the fixed checklist definitions.
func StepDefs() []ChecklistStep {
	return []ChecklistStep{
		{ID: StepIMEI, Title: "Confirm device IMEI", Status: StepPending},
		{ID: StepVehicle, Title: "Select vehicle", Status: StepPending},
		{ID: StepAssign, Title: "Assign device to vehicle", Status: StepPending},
		{ID: StepComms, Title: "Wait for device communications", Status: StepPending},
		{ID: StepGPS, Title: "Verify GPS fix", Status: StepPending},
		{ID: StepExtPower, Title: "Confirm external power", Status: StepPending},
		{ID: StepIgnition, Title: "Confirm ignition signal", Status: StepPending},
		{ID: StepPhotos, Title: "Capture install evidence photos", Status: StepPending},
		{ID: StepNotes, Title: "Add installer notes", Status: StepPending},
		{ID: StepResult, Title: "Record pass or fail", Status: StepPending},
	}
}

// DefaultChecklist returns a fresh pending checklist.
func DefaultChecklist() []ChecklistStep {
	defs := StepDefs()
	out := make([]ChecklistStep, len(defs))
	copy(out, defs)
	return out
}

// CanTransition reports whether from→to is allowed.
func CanTransition(from, to string) bool {
	allowed := map[string][]string{
		StatusDraft:      {StatusInProgress},
		StatusInProgress: {StatusPassed, StatusFailed},
	}
	for _, t := range allowed[from] {
		if t == to {
			return true
		}
	}
	return false
}

// IsSignalStep reports whether the step can auto-pass from VCS.
func IsSignalStep(stepID string) bool {
	switch stepID {
	case StepComms, StepGPS, StepExtPower, StepIgnition:
		return true
	default:
		return false
	}
}

// EvalSignalStep returns whether the signal satisfies the step (ok), and whether
// data was present (hasData). When hasData is false the UI may allow manual confirm.
func EvalSignalStep(stepID string, sig SignalSnapshot, now time.Time) (ok, hasData bool) {
	switch stepID {
	case StepComms:
		hasData = sig.Presence != "" || sig.DeviceState != "" || sig.LastMessageAt != nil
		ok = sig.Presence == "online" || sig.DeviceState == "online"
		return ok, hasData
	case StepGPS:
		hasData = sig.LastPositionAt != nil && sig.Lat != nil && sig.Lng != nil
		if !hasData {
			return false, false
		}
		ok = now.Sub(sig.LastPositionAt.UTC()) <= GPSFreshness
		return ok, true
	case StepExtPower:
		hasData = sig.ExtPower != nil
		if !hasData {
			return false, false
		}
		return *sig.ExtPower, true
	case StepIgnition:
		hasData = sig.Ignition != nil
		if !hasData {
			return false, false
		}
		return *sig.Ignition, true
	default:
		return false, false
	}
}

// ValidStepID reports whether id is a known checklist step.
func ValidStepID(id string) bool {
	id = strings.TrimSpace(id)
	for _, s := range StepDefs() {
		if s.ID == id {
			return true
		}
	}
	return false
}

// PhotoCount returns evidence photo count on the photos step.
func PhotoCount(checklist []ChecklistStep) int {
	for _, s := range checklist {
		if s.ID == StepPhotos {
			return len(s.PhotoKeys)
		}
	}
	return 0
}

// StepByID finds a checklist step.
func StepByID(checklist []ChecklistStep, id string) (ChecklistStep, bool) {
	for _, s := range checklist {
		if s.ID == id {
			return s, true
		}
	}
	return ChecklistStep{}, false
}
